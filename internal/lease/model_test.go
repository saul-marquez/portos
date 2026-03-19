// internal/lease/model_test.go
package lease_test

import (
	"testing"
	"time"

	"github.com/saul-marquez/portos/internal/lease"
)

func TestIsExpired_Permanent(t *testing.T) {
	l := &lease.Lease{Permanent: true}
	if l.IsExpired() {
		t.Error("permanent lease should never be expired")
	}
}

func TestIsExpired_Future(t *testing.T) {
	exp := time.Now().Add(time.Hour)
	l := &lease.Lease{Permanent: false, ExpiresAt: &exp}
	if l.IsExpired() {
		t.Error("lease expiring in the future should not be expired")
	}
}

func TestIsExpired_Past(t *testing.T) {
	exp := time.Now().Add(-time.Minute)
	l := &lease.Lease{Permanent: false, ExpiresAt: &exp}
	if !l.IsExpired() {
		t.Error("lease with past expiry should be expired")
	}
}

func TestIsExpired_NilExpiry(t *testing.T) {
	l := &lease.Lease{Permanent: false, ExpiresAt: nil}
	if l.IsExpired() {
		t.Error("lease with nil expiry and permanent=false should not be considered expired")
	}
}
