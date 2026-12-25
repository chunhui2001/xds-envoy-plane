package gsql

import "testing"

func TestDoMaster_Nests(t *testing.T) {
	if masterReaders.Load() != 0 {
		t.Fatalf("depth = %d", masterReaders.Load())
	}

	DoMaster(func() {
		if masterReaders.Load() != 1 {
			t.Fatalf("depth = %d, want 1", masterReaders.Load())
		}
		DoMaster(func() {
			if masterReaders.Load() != 2 {
				t.Fatalf("depth = %d, want 2", masterReaders.Load())
			}
		})
		if masterReaders.Load() != 1 {
			t.Fatalf("depth = %d, want 1", masterReaders.Load())
		}
	})

	if masterReaders.Load() != 0 {
		t.Fatalf("depth = %d, want 0", masterReaders.Load())
	}
}

func TestDoMaster_NilFn(t *testing.T) {
	DoMaster(nil)
	if masterReaders.Load() != 0 {
		t.Fatalf("depth = %d", masterReaders.Load())
	}
}
