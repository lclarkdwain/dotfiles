package priv

import "testing"

func TestSetMDNS(t *testing.T) {
	in := "passwd: files\nhosts: mymachines resolve [!UNAVAIL=return] files myhostname dns\n"
	out, changed, err := SetMDNS([]byte(in), false)
	want := "passwd: files\nhosts: mymachines mdns4_minimal [NOTFOUND=return] resolve [!UNAVAIL=return] files myhostname dns\n"
	if err != nil || !changed || string(out) != want {
		t.Fatalf("%q %v %v", out, changed, err)
	}
	if _, changed, _ := SetMDNS(out, false); changed {
		t.Error("added twice")
	}
	back, changed, _ := SetMDNS(out, true)
	if !changed || string(back) != "passwd: files\nhosts: mymachines resolve [!UNAVAIL=return] files myhostname dns\n" {
		t.Fatalf("remove: %q", back)
	}
	if _, _, err := SetMDNS([]byte("passwd: files\n"), false); err == nil {
		t.Error("no hosts line accepted")
	}
	out, _, _ = SetMDNS([]byte("hosts: files\n"), false)
	if string(out) != "hosts: files mdns4_minimal [NOTFOUND=return]\n" {
		t.Errorf("no resolve: %q", out)
	}
}

func TestSetHomeNetwork(t *testing.T) {
	u1, u2 := "0b7c1b8e-1111-4a3b-9c2d-123456789abc", "0b7c1b8e-2222-4a3b-9c2d-123456789abc"
	out, changed, err := SetHomeNetwork(nil, u1, "Home\nWiFi", false)
	if err != nil || !changed || string(out) != "# Home networks for overdrive ssh server: a connection UUID, then its name. Written by overdrive.\n"+u1+" HomeWiFi\n" {
		t.Fatalf("%q %v %v", out, changed, err)
	}
	if _, changed, _ := SetHomeNetwork(out, u1, "x", false); changed {
		t.Error("added twice")
	}
	out, _, _ = SetHomeNetwork(out, u2, "Wired", false)
	out, changed, _ = SetHomeNetwork(out, u1, "", true)
	if !changed || string(out) != "# Home networks for overdrive ssh server: a connection UUID, then its name. Written by overdrive.\n"+u2+" Wired\n" {
		t.Fatalf("remove: %q", out)
	}
	if _, _, err := SetHomeNetwork(nil, "../etc", "x", false); err == nil {
		t.Error("bad UUID accepted")
	}
}
