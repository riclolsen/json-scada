package catalog

import "testing"

func TestProfiles(t *testing.T) {
	for _, name := range Plugins() {
		p, _ := Lookup(name)
		if p.Measurement == "" || len(p.Platforms) == 0 || len(p.DefaultFields) == 0 {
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
