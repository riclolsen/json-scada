#!/bin/bash

# INSTALL SCRIPT FOR JSON-SCADA ON RHEL 9/10 AND COMPATIBLE PLATFORMS (ROCKY, ALMA; x86-64 AND ARM64)
# Runs JSON-SCADA in this checkout as the user that owns it, whatever its name and folder.
JS_EL=$(rpm -E %rhel)
case $JS_EL in
    9|10) ;;
    *) echo "Unsupported RHEL major version: $JS_EL (supported: 9, 10)"; exit 1 ;;
esac
case $(uname -m) in
    x86_64) JS_ARCH=amd64 ;;
    aarch64|arm64) JS_ARCH=arm64 ;;
    *) echo "Unsupported CPU architecture: $(uname -m)"; exit 1 ;;
esac

# Execute commands below, as the user that will run JSON-SCADA, to prepare for this script:
# sudo dnf -y install git
# cd ~
# git clone --recurse-submodules https://github.com/riclolsen/json-scada --config core.autocrlf=input
# cd json-scada/platform-rhel
# sudo sh ./json-scada-install.sh

# AFTER INSTALLATION
# OPEN BROWSER AT http://localhost (must allow popups for issuing controls)
# Default credentials: admin / jsonscada
# Metabase credentials: json@scada.com / jsonscada123

cd "$(dirname "$0")" || exit 1
sudo chmod +x *.sh

# Sets JS_USERNAME, JS_HOME and JS_ROOT. Re-running this script over an existing installation upgrades it: databases, conf/ and locally
# changed configuration files are kept (see ../platform-linux/install-lib.sh).
. ../platform-linux/install-lib.sh
js_begin

js_build_prerequisites_failed() {
    js_log 'ERROR: Could not install build prerequisites; installation aborted.'
    [ "$JS_IS_UPGRADE" != 1 ] || js_restore_programs
    exit 1
}

sudo dnf -y update 
sudo dnf -y group install --with-optional "Development Tools" ".NET Development" || js_build_prerequisites_failed
sudo dnf -y remove golang nodejs java-17-openjdk-headless java-1.8.0-openjdk-headless inkscape
sudo dnf -y install maven java-21-openjdk-devel || js_build_prerequisites_failed
# AppStream modules exist on RHEL 9 only
[ "$JS_EL" != 9 ] || sudo dnf -qy module disable postgresql nodejs
# subscription-manager exists on RHEL only, not on Rocky/Alma
! command -v subscription-manager >/dev/null 2>&1 || sudo subscription-manager repos --enable codeready-builder-for-rhel-$JS_EL-$(arch)-rpms
sudo dnf -y install https://dl.fedoraproject.org/pub/epel/epel-release-latest-$JS_EL.noarch.rpm
sudo dnf -y install epel-release 
sudo dnf config-manager --set-enabled crb
sudo dnf -y install tar vim nano nginx wget chkconfig dotnet-sdk-8.0 java-21-openjdk php cmake libpcap-devel cyrus-sasl-lib cyrus-sasl-devel sqlite-devel glibc-langpack-en
# Python for the CIM-EMS venv (src/cim-ems/install.sh needs Python 3.10+)
if [ "$JS_EL" = 9 ]; then
    sudo dnf -y install python3-tkinter python3.12 python3.12-pip
else
    sudo dnf -y install python3 python3-pip
fi
sudo dnf -y install curl --allowerasing
sudo dnf -y install policycoreutils-python-utils setools-console audit

# docker/podman can be used to run DNP3 and OPC-DA on linux
sudo dnf install -y yum-utils
sudo yum-config-manager --add-repo https://download.docker.com/linux/rhel/docker-ce.repo
if [ "$JS_ARCH" = amd64 ]; then
    sudo dnf -y install podman
    if [ "$JS_EL" = 9 ]; then
        sudo dnf -y install docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
        sudo systemctl enable docker
        sudo systemctl start docker
    fi
fi
#sudo usermod -aG docker $JS_USERNAME
#sudo chmod 777 /var/run/docker.sock

# ffmpeg from RPM Fusion (RHEL 9 only)
if [ "$JS_EL" = 9 ]; then
    sudo dnf install -y --nogpgcheck https://mirrors.rpmfusion.org/free/el/rpmfusion-free-release-$JS_EL.noarch.rpm https://mirrors.rpmfusion.org/nonfree/el/rpmfusion-nonfree-release-$JS_EL.noarch.rpm
    sudo dnf install -y ffmpeg ffmpeg-devel
    sudo dnf remove -y python3-circuitbreaker
fi

#sudo dnf install -y flatpak
#flatpak remote-add --user --if-not-exists flathub https://flathub.org/repo/flathub.flatpakrepo
#flatpak install --user flathub org.inkscape.Inkscape -y
#sudo -u $JS_USERNAME sh -c 'cp ../src/inkscape-extension/scada.inx ~/.var/app/org.inkscape.Inkscape/config/inkscape/extensions/'
#sudo -u $JS_USERNAME sh -c 'cp ../src/inkscape-extension/scada.py ~/.var/app/org.inkscape.Inkscape/config/inkscape/extensions/'

sudo update-crypto-policies --set LEGACY

wget --inet4-only -N https://go.dev/dl/go1.27.1.linux-$JS_ARCH.tar.gz
sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf go1.27.1.linux-$JS_ARCH.tar.gz
sudo -u $JS_USERNAME sh -c 'export PATH=$PATH:/usr/local/go/bin'
js_append_once "$JS_HOME/.bashrc" 'export PATH=$PATH:/usr/local/go/bin' $JS_USERNAME
source ~/.bashrc

# for mongodb 
# https://www.mongodb.com/docs/manual/tutorial/transparent-huge-pages/
# https://www.mongodb.com/docs/manual/administration/production-checklist-operations/
js_append_once /etc/sysctl.conf 'vm.max_map_count=102400'
sudo tee /etc/systemd/system/disable-transparent-huge-pages.service  <<EOF
Description=Disable Transparent Huge Pages (THP)
DefaultDependencies=no
After=sysinit.target local-fs.target
Before=mongod.service
[Service]
Type=oneshot
ExecStart=/bin/sh -c 'echo never | tee /sys/kernel/mm/transparent_hugepage/enabled > /dev/null'
[Install]
WantedBy=basic.target
EOF
sudo systemctl enable disable-transparent-huge-pages
sudo systemctl daemon-reload
sudo systemctl start disable-transparent-huge-pages

sudo tee /etc/yum.repos.d/mongodb-org-8.0.repo <<EOF
[mongodb-org-8.0]
name=MongoDB Repository
baseurl=https://repo.mongodb.org/yum/redhat/9/mongodb-org/8.2/\$basearch/
gpgcheck=1
enabled=1
gpgkey=https://pgp.mongodb.com/server-8.0.asc
EOF
sudo tee /etc/yum.repos.d/influxdata.repo <<EOF
[influxdata]
name = InfluxData Repository - Stable
baseurl = https://repos.influxdata.com/stable/\$basearch/main
enabled = 1
gpgcheck = 1
gpgkey = https://repos.influxdata.com/influxdata-archive.key
EOF
#sudo tee /etc/yum.repos.d/grafana.repo <<EOF
#[grafana]
#name=grafana
#baseurl=https://packages.grafana.com/oss/rpm
#repo_gpgcheck=1
#enabled=1
#gpgcheck=1
#gpgkey=https://packages.grafana.com/gpg.key
#sslverify=1
#sslcacert=/etc/pki/tls/certs/ca-bundle.crt
#EOF
sudo tee /etc/yum.repos.d/timescale_timescaledb.repo <<EOL
[timescale_timescaledb]
name=timescale_timescaledb
baseurl=https://packagecloud.io/timescale/timescaledb/el/$(rpm -E %{rhel})/\$basearch
repo_gpgcheck=1
gpgcheck=0
enabled=1
gpgkey=https://packagecloud.io/timescale/timescaledb/gpgkey
sslverify=1
sslcacert=/etc/pki/tls/certs/ca-bundle.crt
metadata_expire=300
EOL
sudo dnf -y update 
js_pg_prepare 18
sudo dnf -y install https://download.postgresql.org/pub/repos/yum/reporpms/EL-$(rpm -E %{rhel})-$(arch)/pgdg-redhat-repo-latest.noarch.rpm
if [ "$JS_ARCH" = arm64 ]; then
    sudo cp /etc/yum.repos.d/pgdg-redhat-all.repo.rpmnew /etc/yum.repos.d/pgdg-redhat-all.repo
    sudo dnf -y --enablerepo=pgdg18 update
    curl -s https://packagecloud.io/install/repositories/timescale/timescaledb/script.rpm.sh | sudo bash
fi
sudo dnf -y install postgresql18 postgresql18-contrib
if [ "$JS_ARCH" = amd64 ]; then
    # earlier installers used the Apache licensed build on RHEL 10
    if ! rpm -q timescaledb_18 >/dev/null 2>&1 || js_ts_replace_apache 18; then
        sudo dnf -y install timescaledb-2-postgresql-18 timescaledb-toolkit-postgresql-18
        js_ts_restore_files 18
    fi
else
    # Timescale has no ARM64 packages: PGDG build, Apache licensed (no retention policies, see js_pg_retention)
    sudo dnf -y install timescaledb_18
fi
[ -n "$JS_PG_KEEP_MAJOR" ] || sudo test -f /var/lib/pgsql/18/data/PG_VERSION || sudo /usr/pgsql-18/bin/postgresql-18-setup initdb
# config postgresql local connections with trust method
[ -n "$JS_PG_KEEP_MAJOR" ] || js_install_config pg_hba.conf /var/lib/pgsql/18/data/pg_hba.conf
[ -n "$JS_PG_KEEP_MAJOR" ] || sudo chown postgres:postgres /var/lib/pgsql/18/data/pg_hba.conf
if [ -z "$JS_PG_KEEP_MAJOR" ]; then
    JS_F=/var/lib/pgsql/18/data/postgresql.conf
    js_install_config postgresql.conf $JS_F
    JS_PGCONF_RC=$?
    sudo chown postgres:postgres $JS_F
    # tune only the shipped file, never one with local changes; record it so that upgrades know it as ours
    if [ "$JS_PGCONF_RC" = 0 ] && command -v timescaledb-tune >/dev/null 2>&1; then
        sudo timescaledb-tune -yes --pg-config=/usr/pgsql-18/bin/pg_config
        js_record $JS_F
    fi
fi
sudo systemctl enable postgresql-${JS_PG_KEEP_MAJOR:-18}

for JS_F in json_scada_*.conf; do js_install_config $JS_F /etc/nginx/conf.d/$JS_F; done
js_install_config nginx.conf /etc/nginx/nginx.conf
sudo setsebool -P httpd_can_network_connect 1
sudo systemctl enable nginx
sudo systemctl enable php-fpm

sudo dnf -y install mongodb-org 
sudo rpm -e mongodb-org mongodb-mongosh
sudo dnf -y install mongodb-org mongodb-mongosh-shared-openssl3
js_install_config mongod.conf /etc/mongod.conf
sudo systemctl enable mongod

# Telegraf, run by the TELEGRAF driver of JSON-SCADA (1.40.0 or later). A telegraf service installed
# before is left as it is.
JS_HAD_TELEGRAF=0
! command -v telegraf >/dev/null 2>&1 || JS_HAD_TELEGRAF=1
sudo dnf -y install telegraf
[ "$JS_HAD_TELEGRAF" = 0 ] || sudo dnf -y upgrade telegraf
[ "$JS_HAD_TELEGRAF" = 1 ] || sudo systemctl disable --now telegraf

sudo dnf -y install supervisor
# grafana.ini is Grafana's own config, not a supervisor program
js_retire_telegraf_listener
js_install_inis . /etc/supervisord.d grafana.ini
js_install_config supervisord.conf /etc/supervisord.conf
JS_SUPCONF_RC=$?
# JSON-SCADA process manager: dir for driver services created from the AdminUI.
# Owned by the service user so services can be managed without root; scanned by supervisord.
sudo -u $JS_USERNAME mkdir -p "$JS_ROOT/conf/supervisor.d"
# installers before 0.72 could point the include at /root
[ "$JS_ROOT" = /root/json-scada ] || sudo sed -i "s#/root/json-scada/conf/supervisor.d#$JS_ROOT/conf/supervisor.d#" /etc/supervisord.conf
if ! grep -q "$JS_ROOT/conf/supervisor.d" /etc/supervisord.conf; then
  sudo sed -i "s#^files *= *supervisord.d/\*.ini#files = supervisord.d/*.ini $JS_ROOT/conf/supervisor.d/*.ini#" /etc/supervisord.conf
fi
[ "$JS_SUPCONF_RC" != 0 ] || js_record /etc/supervisord.conf
sudo systemctl enable supervisord

sudo dnf install -y https://dl.grafana.com/grafana/release/13.2.2/grafana_13.2.2_34846740809_linux_$JS_ARCH.rpm
#sudo dnf -y install grafana
js_install_config grafana.ini /etc/grafana/grafana.ini
sudo systemctl enable grafana-server

sudo -u $JS_USERNAME sh -c 'mkdir -p ../metabase'
sudo -u $JS_USERNAME sh -c 'wget --inet4-only https://downloads.metabase.com/v0.63.17.x/metabase.jar -O ../metabase/metabase.jar'

sudo -u $JS_USERNAME sh -c 'curl -fsSL https://rpm.nodesource.com/setup_24.x -o nodesource_setup.sh'
sudo bash nodesource_setup.sh
sudo dnf -y install nodejs

sudo systemctl daemon-reload
sudo systemctl restart postgresql-${JS_PG_KEEP_MAJOR:-18}
sudo systemctl restart mongod

if [ "$JS_PG_HAS_DATA" = 1 ]; then
    js_pg_upgrade
else
    psql -U postgres -w -h localhost -f ../sql/create_tables.sql template1
    psql -U postgres -w -h localhost -f ../sql/metabaseappdb.sql metabaseappdb
    psql -U postgres -w -h localhost -f ../sql/grafanaappdb.sql grafanaappdb
    [ "$JS_ARCH" != amd64 ] || psql -U postgres -w -h localhost -d json_scada -c "CREATE EXTENSION timescaledb_toolkit;"
fi
js_pg_retention

JS_SEED_LEVEL_CONTROL=0
if js_mongo_has_data; then
    js_mongo_upgrade
else
    JS_SEED_LEVEL_CONTROL=1
    mongosh json_scada < ../mongo_seed/a_rs-init.js
    mongosh json_scada < ../mongo_seed/b_create-db.js
    mongoimport --db json_scada --collection protocolDriverInstances --type json --file ../demo-docker/mongo_seed/files/demo_instances.json 
    mongoimport --db json_scada --collection protocolConnections --type json --file ../demo-docker/mongo_seed/files/demo_connections_linux.json 
    mongoimport --db json_scada --collection realtimeData --type json --file ../demo-docker/mongo_seed/files/demo_data.json 
    mongoimport --db json_scada --collection processInstances --type json --file ../demo-docker/mongo_seed/files/demo_process_instances.json 
    mongoimport --db json_scada --collection users --type json --file ../demo-docker/mongo_seed/files/demo_users.json 
    mongoimport --db json_scada --collection roles --type json --file ../demo-docker/mongo_seed/files/demo_roles.json 
    # Svedala CIM-EMS demo (ReliCapGrid model, CC BY-SA 4.0): model, bindings, field and result points (x86-64 only)
    if [ "$JS_ARCH" = amd64 ]; then
        mongoimport --db json_scada --collection realtimeData --type json --file ../demo-docker/mongo_seed/files/demo_cim_data.json
        mongoimport --db json_scada --collection cimModels --type json --file ../demo-docker/mongo_seed/files/demo_cim_models.json
        mongoimport --db json_scada --collection cimMeasurementBindings --type json --file ../demo-docker/mongo_seed/files/demo_cim_bindings.json
        mongoimport --db json_scada --collection cimArtifacts.files --type json --file ../demo-docker/mongo_seed/files/demo_cim_artifacts_files.json
        mongoimport --db json_scada --collection cimArtifacts.chunks --type json --file ../demo-docker/mongo_seed/files/demo_cim_artifacts_chunks.json
    fi
    mongosh json_scada --eval "db.realtimeData.updateMany({_id:{\$gt:0}},{\$set:{dbId:'demo'}})"
fi

sudo systemctl restart grafana-server

# SELinux: let mongod read its network tunables in /proc/sys/net (RHEL 10 has no mongod_t, mongod is unconfined)
[ "$JS_EL" != 9 ] || sudo semodule -X 300 -i json-scada-mongod.cil

# Install a local Node-RED runtime for the NODE-RED driver.
# The driver also works with a remote or containerized Node-RED.
sudo -u $JS_USERNAME sh -c 'cd .. && mkdir -p nodered-runtime conf/node-red && npm install --prefix nodered-runtime node-red@4 node-red-contrib-jsonscada'
sudo -u $JS_USERNAME sh -c 'cd .. && { [ -f conf/node-red-settings.js ] || cp conf-templates/node-red-settings.js conf/node-red-settings.js; }'
# Then enable the nodered_driver (and optionally nodered_runtime) supervisor programs.

cd ../platform-linux 
sudo -u $JS_USERNAME env JAVA_HOME=/usr/lib/jvm/java-21-openjdk sh -c 'source ~/.bashrc; export PATH="$JAVA_HOME/bin:$PATH"; ./build.sh'

if [ "$JS_SEED_LEVEL_CONTROL" = 1 ]; then
    sudo -u "$JS_USERNAME" ../bin/iec61131-runtime push --dir ../src/iec61131-go/examples/level_control --deploy --comment "level control demo" --config ../conf/json-scada.json || exit 1
fi

sudo systemctl restart php-fpm
sudo systemctl restart nginx
sudo systemctl start supervisord

sleep 10
[ "$JS_IS_UPGRADE" = 1 ] || sudo supervisorctl status
js_finish
# sudo -u $JS_USERNAME sh -c 'firefox http://localhost &'

echo "To compile and install Inkscape+SAGE, run the following command: sudo sh ./inkscape-plus-sage.sh"
echo "To open web interface run: firefox http://localhost"
echo "Default credentials: admin / jsonscada"
echo "Default Metabase credentials: json@scada.com / jsonscada123"
