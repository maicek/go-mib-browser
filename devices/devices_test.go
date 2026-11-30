package devices

import "testing"

func TestDeviceListOperations(t *testing.T) {
	Mu.Lock()
	origDevs := Devices
	origSel := SelectedDevice
	Devices = []*Device{
		{Name: "DevA", IpAddr: "10.0.0.1"},
		{Name: "DevB", IpAddr: "10.0.0.2"},
		{Name: "DevC", IpAddr: "10.0.0.3"},
	}
	SelectedDevice = 2
	Mu.Unlock()

	t.Cleanup(func() {
		Mu.Lock()
		Devices = origDevs
		SelectedDevice = origSel
		Mu.Unlock()
	})

	if found := FindByName("devb"); found == nil || found.IpAddr != "10.0.0.2" {
		t.Fatalf("expected case-insensitive FindByName to return DevB, got %+v", found)
	}

	// Remove DevA (index 0) while SelectedDevice points to DevC (index 2 -> shifts to 1)
	if err := Devices[0].Remove(); err != nil {
		t.Fatalf("Remove failed: %v", err)
	}

	snap := ListSnapshot()
	if len(snap) != 2 || snap[0].Name != "DevB" || snap[1].Name != "DevC" {
		t.Fatalf("unexpected devices slice after Remove: %+v", snap)
	}
	if sel := GetSelected(); sel == nil || sel.Name != "DevC" {
		t.Fatalf("expected SelectedDevice to remain DevC, got %+v", sel)
	}

	if err := RemoveAt(99); err == nil {
		t.Fatal("expected out-of-range RemoveAt error")
	}
}
