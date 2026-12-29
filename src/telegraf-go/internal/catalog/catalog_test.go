package catalog

import "testing"

func TestOIDs(t *testing.T) {
	got, err := OIDs([]string{"charge=1.3.6.1.2.1.33.1.2.4.0", "load=.1.3.6.1.2.1.33.1.4.4.1.5.1"})
	if err != nil || len(got) != 2 || got[0].OID != ".1.3.6.1.2.1.33.1.2.4.0" || got[1].Name != "load" {
		t.Errorf("%v, %v", got, err)
	}
	for _, bad := range [][]string{
		nil, {"a"}, {"a=sysUpTime.0"}, {"a=1.3"}, {"a b=1.3.6.1"}, {"=1.3.6.1"}, {"a=1.3.6.1", "a=1.3.6.2"},
		{"a=1.3.6.1$X"}, make([]string, MaxOIDs+1),
	} {
		if _, err := OIDs(bad); err == nil {
			t.Errorf("%v was accepted", bad)
		}
	}
}

func TestProfiles(t *testing.T) {
	for _, name := range Plugins() {
		p, _ := Lookup(name)
		// a profile declares fields, or the setting that does
		declared := p.Settings[p.FieldsSetting].Type == "oidList"
		if p.Measurement == "" || len(p.Platforms) == 0 || (len(p.DefaultFields) == 0) != declared {
			t.Errorf("%s: incomplete", name)
		}
		for _, f := range p.DefaultFields {
			if _, ok := p.Fields[f]; !ok {
				t.Errorf("%s: default field %s is not defined", name, f)
			}
		}
		for n, f := range p.Fields {
			if f.Type == "" {
				t.Errorf("%s.%s has no type", name, n)
			}
			if err := f.Check(); err != nil {
				t.Errorf("%s.%s: %v", name, n, err)
			}
		}
		for n, s := range p.Settings {
			if s.Default != nil {
				if _, err := s.check(s.Default); err != nil {
					t.Errorf("%s: default of %s: %v", name, n, err)
				}
			}
		}
	}
}
