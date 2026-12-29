# Installing JSON-SCADA

## Compatible Hardware/OS Platforms

* Windows 10/11 (Home, Pro, Enterprise or IoT) or Server 2019+ x86-64 bits (installer available).

* Most modern Linux x86-64 bits. Recommend Red Hat 9/10 or equivalent such as Rocky or Alma (installer script).

* Linux ARM 64 bits.

* Linux ARM 32 bits (only for protocol drivers). MongoDB does not support any 32 bit OS.

* If using VirtualBox, configure "paravirtualization interface"=KVM, otherwise Nodejs errors may occur.

* MongoDB requires AVX instructions on x86 CPU.

* At least 8 GB of RAM and 15 GB of free disk space, dual core CPU.

A full system can run on a single commodity x86 computer but for high performance and high availability on big systems (> 50.000 tags) it is strongly recommended the following hardware

* Modern Intel Xeon, AMD Epyc or Threadripper server processors with 8+ cores.

* 32 GB RAM or more.

* Exclusive data disks (XFS formatted on Linux) on 512GB+ NVMe SSDs for MongoDB (RAID-1 mirrored for high availability).

* Exclusive data disks on 1TB+ NVMe SSDs for PostgreSQL (RAID-1 mirrored for high availability).

* MongoDB replica set cluster with at least 3 servers (one node can be just arbiter). See https://www.mongodb.com/docs/manual/core/replica-set-architectures/.

* 2 PostgreSQL servers with replication.

For very large systems (like with more than 200.000 tags), a MongoDB sharded cluster may be needed.

For three Docker hosts with a MongoDB replica set, a Patroni-managed TimescaleDB historian, and redundant HMI and acquisition services, follow the [three-node Swarm guide](docker_image.md#three-node-redundant-docker-swarm).

## Windows Installer

The Windows Installer has everything needed to run the system (MongoDB, PostgreSQL, Grafana, Metabase, Nginx, etc.). It is available in the [releases section](https://github.com/riclolsen/json-scada/releases/).

### REQUIREMENTS

* Windows 10/11 64 bits or Server >=2019, Windows PowerShell. At least 15GB of free space in the "C:" drive.
* Administrative rights. corporate Windows policies may cause problems with the creation of services and the opening of TCP ports.
* Free TCP ports 6688, 6689, 27017, 5432, 80, 443, 8080, 3000, 3001, 9000, 20000. Other ports may be required for optional services and protocols.
* If the server already has MongoDB, PostgreSQL, Grafana, Nginx or another webserver, please uninstall, disable or watch out for possible conflicts.
* To upgrade, run the new installer over the existing installation (do not uninstall first: the uninstaller removes the databases). See [Upgrading on Windows](#upgrading-on-windows).

### Upgrading on Windows

Running a newer installer over an existing installation upgrades it in place:

* MongoDB and PostgreSQL data, the `c:\json-scada\conf\` files, SVG displays and the settings of existing services are kept. The demo data is not imported again.
* All JSON-SCADA services are stopped during the upgrade; the ones that were running are restarted at the end.
* `conf\`, the `platform-windows` batch scripts and `mongod.cfg` are first backed up to `c:\json-scada\backup\upgrade_<date>_<time>\`.
* Services added by the new version are registered with their default settings. New collections, indexes and validators are added to MongoDB, its feature compatibility version is raised (single-node replica set) and the TimescaleDB extension is updated.
* If the bundled PostgreSQL major version differs from the data, the previous PostgreSQL binaries are kept in `platform-windows\postgresql-runtime-<version>` and keep serving the data; migrate it later with `pg_upgrade` or `pg_dumpall`.
* Details and warnings are logged to `c:\json-scada\log\upgrade.log`. Installing an older version over a newer one is not supported.

### QUICKSTART

To quickly run the system after installed, open the JSON-SCADA desktop folder and:

  - On the JSON-SCADA desktop folder: execute "_Start_Services".
  - On the JSON-SCADA desktop folder: execute "_JSON SCADA WEB".

The default credentials are user=admin, password=jsonscada. Metabase credentials: username=json@scada.com password=jsonscada123.

The system is preconfigured to connect to a online demo simulation via IEC60870-5-104 protocol with an example point list and some displays.

To issue a command, open the Display Viewer, click on a breaker and push the "Command" button then choose an action like "open" or "close" and push the action button.

The SVG display files are in "c:\json-scada\svg\". The configuration files are in "c:\json-scada\conf\".

To edit and create new SVG displays, use the Inkscape+SAGE (shortcut in the JSON-SCADA folder). 

By default, the system is configured to allow HTTP access only by the local machine.
To allow other IP addresses edit the "c:\json-scada\conf\nginx_access_control.conf" file.
To configure safe remote client access, configure IP address access control, HTTPS, client certificates directly in the Nginx configuration files in "c:\json-scada\conf\".

For more info about configuration please read the protocols documentation.

## RHEL 9/10 and compatible systems (Rocky/Alma), scripted installation

Execute commands below for scripted installation. The user name and folder are examples, see [User and folder](#user-and-folder-linux):

    # firstly create a user that can do "sudo", or use an existing one. Login as this user.

    sudo adduser jsonscada
    sudo usermod -aG wheel jsonscada
    sudo passwd jsonscada
    sudo su - jsonscada

    # if necessary, add the below line to the end of the file /etc/sudoers.
    jsonscada ALL=(ALL) ALL   # Change the user name before you issue the commands

    # next, clone the json-scada repo

    sudo dnf -y install git
    cd /home/jsonscada
    git clone --recurse-submodules https://github.com/riclolsen/json-scada --config core.autocrlf=input
    cd json-scada/platform-rhel

    # one installer for RHEL 9 and 10, x86-64 and ARM64 (version and CPU architecture are detected)
    sudo sh ./json-scada-install.sh

    # to compile and install Inkscape+SAGE, run the following command: 
    sudo sh ./inkscape-plus-sage.sh

Containers are not needed to run JSON-SCADA itself. The installer sets up Podman on x86-64, plus Docker CE on RHEL 9 x86-64 only. It installs neither on ARM64.

## Ubuntu 24.04/26.04, scripted installation

**Ubuntu 24.04 kernel:** MongoDB does not start on Linux kernel 6.19 or later. On 24.04, the installer installs the GA kernel (`linux-generic`), removes the HWE kernel metapackages and holds the kernel, so `apt upgrade` does not move to a newer one. If the machine runs kernel 6.19 or later, the installer removes those kernels, asks to reboot and stops. After the reboot, run the installer again.

Execute commands below for scripted installation. The user name and folder are examples, see [User and folder](#user-and-folder-linux):

    # firstly create a user that can do "sudo", or use an existing one. Login as this user.

    sudo adduser jsonscada
    sudo usermod -aG sudo jsonscada
    sudo passwd jsonscada
    sudo su - jsonscada

    # if necessary, add the below line to the end of the file /etc/sudoers.
    jsonscada ALL=(ALL) ALL   # Change the user name before you issue the commands

    # next, clone the json-scada repo

    sudo apt update
    sudo apt install -y git
    cd /home/jsonscada
    git clone --recurse-submodules https://github.com/riclolsen/json-scada --config core.autocrlf=input
    cd json-scada/platform-ubuntu

    # one installer for Ubuntu 24.04 and 26.04, x86-64 and ARM64 (version and CPU architecture are detected)
    sudo sh ./json-scada-install.sh

    # to compile and install Inkscape+SAGE, run the following command: 
    sudo sh ./inkscape-plus-sage.sh

Both Ubuntu releases install Podman and Docker (`docker.io`). To use Docker without `sudo`, run `sudo usermod -aG docker jsonscada` after the installation and log in again.

## After the installation (Linux)

On the server, open `http://localhost` in a web browser (allow popups to issue commands). The default credentials are user=admin, password=jsonscada. Metabase credentials: username=json@scada.com password=jsonscada123.

By default, HTTP access is allowed only from the local machine. To allow other IP addresses, edit the `allow` list in `/etc/nginx/conf.d/json_scada_http.conf` and reload Nginx.

## User and folder (Linux)

The installer runs JSON-SCADA in the folder where the repository was cloned, as the user that owns it. Any regular user and any folder can be used, for example `/opt/json-scada`:

    sudo git clone --recurse-submodules https://github.com/riclolsen/json-scada /opt/json-scada --config core.autocrlf=input
    sudo chown -R scada: /opt/json-scada
    cd /opt/json-scada/platform-rhel    # or platform-ubuntu
    sudo sh ./json-scada-install.sh

* The user cannot be root. The path can have only letters, digits and `. _ - /`.
* `sudo JS_USERNAME=scada sh ./json-scada-install.sh` selects a user other than the owner; it must be able to write to the installation folder. The user name can have only letters, digits and `. _ @ -`.
* Upgrades keep the user and folder of the existing installation. The installer stops if they are different: moving an installation is not supported.
* One installation per machine: the databases, the web server and the TCP ports are shared.
* The default passwords do not depend on the user name.

## Upgrading a scripted Linux installation

Update the checkout and run the same installer again; it detects the existing installation and upgrades it:

    cd /home/jsonscada/json-scada    # the installation folder
    git pull --recurse-submodules
    cd platform-ubuntu    # or platform-rhel (also for installations made from the former per-version folders)
    sudo sh ./json-scada-install.sh

Installations made with earlier installers have local file mode changes on the platform scripts. If `git pull` refuses because of them, pull with `git -c core.fileMode=false pull --recurse-submodules`.

If `git pull` refuses because `conf/json-scada.json` was changed locally, copy the file aside, run `git checkout conf/json-scada.json`, pull and copy it back.

* MongoDB and PostgreSQL data, `conf/`, SVG displays and the AdminUI driver services in `conf/supervisor.d` are kept. The demo database is not imported again.
* Supervisor programs are stopped during the upgrade; the ones that were running are started again at the end.
* System configuration files installed by the script (Nginx, MongoDB, PostgreSQL, Grafana, Supervisor) are updated only if they were not changed locally. A changed file is kept and the new version is written next to it as `<file>.jsnew`. Supervisor program files take the new version but keep their `autostart` setting.
* `conf/`, the Supervisor program files and every replaced system file are first backed up to `backup/upgrade_<date>_<time>/` in the checkout.
* New MongoDB collections, indexes and validators are added, its feature compatibility version is raised (single-node replica set) and the TimescaleDB extensions are updated.
* An upgrade from a version with the `TELEGRAF-LISTENER` driver removes its programs and the Telegraf files installed for it, and disables its records: see [Replacing the Telegraf UDP listener](#replacing-the-telegraf-udp-listener).
* History is deleted after 45 days, by a TimescaleDB policy or, where TimescaleDB is the Apache licensed build (RHEL ARM64, or RHEL x86-64 while the installer cannot yet replace that build), by the `json-scada-hist-retention.timer` systemd timer. Installations on RHEL 10 or ARM64 made by earlier versions had no retention: the upgrade adds it only when no data is older than 45 days, otherwise nothing is deleted and the command to enable it is printed.
* If the PostgreSQL data is in an older major version cluster than the one the script installs, that cluster keeps serving JSON-SCADA unchanged; the script prints the commands to migrate it.
* Details and warnings are logged to `log/upgrade.log`. Set `JS_ASSUME_YES=1` to run without the confirmation prompt (`sudo JS_ASSUME_YES=1 sh ./json-scada-install.sh`). Checking out an older version and running the installer (downgrade) is not supported.

### Replacing the Telegraf UDP listener

The [TELEGRAF driver](../src/telegraf-go/README.md) replaces the UDP driver of earlier versions. Upgrading disables the `TELEGRAF-LISTENER` instances and connections, marks their points invalid and prints their numbers. Nothing is converted or deleted.

1. Before upgrading, back up the database (`mongodump`; the installers back up `conf/` but not the data), export the project and note which displays, calculations and alarm rules use the points of the listener.
2. Upgrade. Create a new connection with a new number and namespace for each sender. Preview it.
3. On each sender, replace the `[[outputs.socket_writer]]` output by the `outputs.http` block of its connection. Metrics of the server itself are better collected by a managed connection, such as the `mongodb` input for the MongoDB dashboards of Grafana.
4. Point displays and rules to the new tags, then delete the old records and points.

Tag names, addresses and history series differ from those of the listener. To go back, stop the TELEGRAF driver, remove the `telegraf_manager` program, reinstall the previous version and restore that dump and `conf/`.

## Manual Installation

To install JSON-SCADA manually, it is required to install all the requirements first. There is no point reproducing original installation instructions for each upstream project. Here are links and relevant information specific to JSON-SCADA.

### 1. MongoDB Server

Versions 8.x.x - Lower versions are not tested or supported. The Docker image uses 9.x; newer versions can work but were not tested.

* https://www.mongodb.com/try/download/community
* https://docs.mongodb.com/manual/installation/

The _MongoDB Atlas_ cloud service is also compatible.

The _Replica Set_ feature must be enabled, even when just one server is used because this is necessary for Change Streams to work.

MongoDB supports many architectures, it is very flexible. You can deploy on just one server, on the classic 3 member replica set or on a big sharded cluster (with MongoS and config servers).

On untrusted networks or networks open to the Internet it is important to use TLS for MongoDB connections. Consult the MongoDB docs to learn how to configure connections using certificates. Configure "c:\json-scada\conf\json-scada.json" accordingly. MongoDB user auth is optional.

* https://docs.mongodb.com/manual/tutorial/configure-ssl/
* https://www.mongodb.com/docs/manual/core/authentication/

### 2. PostgreSQL / TimescaleDB

PostgreSQL version 18. TimescaleDB version 2.x.x. Previous versions can work but are not recommended. Newer versions can work but were not tested.

* https://www.timescale.com/products
* https://docs.timescale.com/latest/getting-started/installation
* https://www.postgresql.org/download/

On untrusted networks or networks open to the Internet it is important to secure PostgreSQL connections. Consult the PostgreSQL docs to learn how to configure connections using certificates.

* https://www.postgresql.org/docs/18/ssl-tcp.html

Replication to a Standby server is recommended for high availability.

* https://www.postgresql.org/docs/18/different-replication-solutions.html
* https://www.postgresql.org/docs/18/warm-standby.html#STANDBY-SERVER-OPERATION

### 3. Grafana

Grafana version 13.x.x, OSS or Enterprise editions. Previous versions may work but are not recommended.

* https://grafana.com/grafana/download
* https://grafana.com/docs/grafana/latest/installation/

If certificates are configured for PostgreSQL connections to the server, it must be also configured in the Grafana PostgreSQL data source to access the historian data.

### 4. Node.js

* Node.js version 24.x.x or later. Previous versions may work, but are not tested or supported.
* https://nodejs.org/en/

### 5. Golang

* Golang version 1.27.x or later. Previous versions may work, but are not tested or supported.
* https://golang.org/dl/

### 6. DotNet

* DotNet SDK 8.0.x, to build the .NET drivers for Windows. The Windows installer includes the 8.0 and 10.0 runtimes. Previous versions are not tested or supported.
* The Linux installers install SDK 8.0 (Ubuntu 24.04 and RHEL) or SDK 10.0 (Ubuntu 26.04).
* https://dotnet.microsoft.com/download

### 7. Other recommended software tools

* Inkscape SAGE or SCADAvis.io SVG Editor for synoptic display creation - https://www.microsoft.com/en-us/p/scadavisio-synoptic-editor/9p9905hmkz7x . Available only for Windows.
* OpenSSL 3.x (for Windows) - https://slproweb.com/products/Win32OpenSSL.html.
* WinSW 2.x (for Windows, WinSW-x64.exe saved as WinSW.exe) - https://github.com/winsw/winsw
* Visual Studio Community (for Windows) - https://visualstudio.microsoft.com/vs/community/
* Supervisor (for Linux) - http://supervisord.org/installing.html
* Visual Studio Code - https://code.visualstudio.com/
* Nginx or some other web server - https://nginx.org/.
* MongoDB Compass - https://www.mongodb.com/products/compass
* Git - https://git-scm.com/
* Metabase - https://www.metabase.com/start/oss/

## JSON-SCADA Processes - Build and Setup

Download the code from the online repo

* https://github.com/riclolsen/json-scada

Or do a git clone

    git clone --recurse-submodules https://github.com/riclolsen/json-scada --config core.autocrlf=input

Build the code using the adequate script for the host platform:

* https://github.com/riclolsen/json-scada/blob/master/platform-linux/build.sh

* https://github.com/riclolsen/json-scada/blob/master/platform-windows/build.bat

Configure the conf/json-scada.json file to define the node name and to point to the MongoDB server. Processes will look for the config file on the _APPDIR_/conf/ folder.

* [Config File Documentation](../conf/README.md)

Initiate/seed the MongoDB database.

* https://github.com/riclolsen/json-scada/blob/master/mongo_seed/init.sh

Initiate the Postgresql database.

    cd json-scada/sql
    psql -h 127.0.0.1 -U postgres -w -f create_tables.sql

* https://github.com/riclolsen/json-scada/blob/master/sql/create_tables.sql

The historian rows reach PostgreSQL through SQL files queued in `json-scada/sql`, loaded by the _process_pg_hist_ and _process_pg_rtdata_ services. See [src/process_pg_sql](../src/process_pg_sql/README.md) and [PostgreSQL connection settings](postgresql_connection.md): `postgresqlConnectionString` in `conf/json-scada.json`, which `PG*` environment variables override, and a _.pgpass_ file for the password.

Processes can be distributed on distinct servers, each server must have a different node name.

Multiple JSON-SCADA systems can run on the same server; each one must have distinct MongoDB and PostgreSQL databases, a separate folder structure and distinct HTTP listen ports.

It is recommended to run JSON-SCADA processes as services or daemons. On Linux, use the _Supervisor_ tool to manage processes. On Windows, run processes as Windows services with the WinSW tool.

### Supervisor Configuration (Linux)

Install supervisor for your OS

* http://supervisord.org/installing.html

The platform installers already install supervisor and copy the program definitions:

* Ubuntu: `platform-ubuntu/supervisord.conf` -> `/etc/supervisor/supervisord.conf`,
  and `platform-ubuntu/*.ini` -> `/etc/supervisor/conf.d/`.
* RHEL: `platform-rhel/supervisord.conf` -> `/etc/supervisord.conf`, and
  `platform-rhel/*.ini` -> `/etc/supervisord.d/`.

For a manual installation, do the same with the directory for your distribution
(`platform-rhel` or `platform-ubuntu`):

    sudo apt install -y supervisor          # or: sudo dnf install -y supervisor
    sudo cp platform-ubuntu/supervisord.conf /etc/supervisor/supervisord.conf
    sudo cp platform-ubuntu/*.ini /etc/supervisor/conf.d/
    # grafana.ini is Grafana's own config; remove the other one if systemd runs Grafana
    sudo rm /etc/supervisor/conf.d/grafana.ini /etc/supervisor/conf.d/grafana_server.ini

    # or, on RHEL-compatible systems:
    sudo cp platform-rhel/supervisord.conf /etc/supervisord.conf
    sudo cp platform-rhel/*.ini /etc/supervisord.d/
    sudo rm /etc/supervisord.d/grafana.ini

The installers do it, but for a manual installation adjust the `/home/jsonscada/json-scada` paths and the `user=` line in the `.ini` files
if you installed elsewhere. Programs that ship with `autostart=false` stay stopped until
you start them.

The AdminUI creates driver service programs in `conf/supervisor.d`. For supervisor to load them, create this folder, owned by the user that runs JSON-SCADA, and add it to the `[include]` section of `supervisord.conf` (use your user and folder):

    sudo -u jsonscada mkdir -p /home/jsonscada/json-scada/conf/supervisor.d
    sudo sed -i 's#^files *=.*#& /home/jsonscada/json-scada/conf/supervisor.d/*.ini#' /etc/supervisor/supervisord.conf   # RHEL: /etc/supervisord.conf

Execute the supervisor daemon:

    sudo supervisord -c /etc/supervisor/supervisord.conf   # RHEL: -c /etc/supervisord.conf

Use the manager tool to start, stop and monitor the system:

    supervisorctl
        start all
        status
        tail -f cs_data_processor
        help

### WinSW Configuration on Windows (not necessary if used the Windows installer)

Save the WinSW 2.x executable (WinSW-x64.exe from https://github.com/winsw/winsw/releases) as "c:\json-scada\platform-windows\WinSW.exe".

Each service is defined by an XML file in "c:\json-scada\platform-windows\service-templates\" (executable, arguments, working directory, environment, start mode, log file). Create the services from an administrator command prompt (existing services are kept as they are):

    c:\json-scada\platform-windows\create_services.bat

or, for some services only:

    powershell -ExecutionPolicy Bypass -File c:\json-scada\platform-windows\winsw-services.ps1 -Action Install -Name calculations,iec104client

Each installed service has its live configuration "c:\json-scada\platform-windows\services\JSON_SCADA_<name>.xml" next to its service binary "JSON_SCADA_<name>.exe" (a hard link to, or copy of, WinSW.exe). Edit the XML and restart the service to change it (start mode and failure actions are set when the service is installed: use `sc config`, or `winsw-services.ps1 -Action Install -Force -Name <name>` to re-create it from its template). The output goes to "c:\json-scada\log\<name>.out.log" and "<name>.err.log", rolled at 10 MB with one rolled file kept. WinSW restarts a process that exits with a non-zero code after 2 seconds; a process that exits with code 0 stops its service.

To manage services use (admin PowerShell)

    Start-Service JSON_SCADA_<name>
    Stop-Service JSON_SCADA_<name>
    Restart-Service JSON_SCADA_<name>
    Get-Service JSON_SCADA_*
    powershell -ExecutionPolicy Bypass -File c:\json-scada\platform-windows\winsw-services.ps1 -Action Status
    powershell -ExecutionPolicy Bypass -File c:\json-scada\platform-windows\winsw-services.ps1 -Action Remove -Name <name>

Services created by NSSM in older installations are converted with the same settings by `winsw-services.ps1 -Action Migrate` (the installer does it on upgrade).

    
