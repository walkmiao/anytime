package service

import "testing"

func TestValidateMockBootstrapPassword(t *testing.T) {
	if err := ValidateMockBootstrapPassword("jianxinOnline@123"); err != nil {
		t.Fatalf("expected valid password, got %v", err)
	}
	if err := ValidateMockBootstrapPassword("wrong"); err == nil {
		t.Fatalf("expected error for wrong password")
	}
	if err := ValidateMockBootstrapPassword(""); err == nil {
		t.Fatalf("expected error for empty password")
	}
}
