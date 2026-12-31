package spec

import "testing"

func TestValidEpicID(t *testing.T) {
	for id, want := range map[string]bool{"EP-01": true, "EP-123": true, "EP-1": false, "ep-01": false, "EP-01 && x": false, "": false} {
		if ValidEpicID(id) != want {
			t.Errorf("ValidEpicID(%q) = %v", id, !want)
		}
	}
}
