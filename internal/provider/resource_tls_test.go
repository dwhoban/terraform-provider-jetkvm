package provider

import "testing"

func TestSamePEM(t *testing.T) {
	a := "-----BEGIN CERTIFICATE-----\nAQID\n-----END CERTIFICATE-----\n"
	b := "\r\n-----BEGIN CERTIFICATE-----\r\nAQID\r\n-----END CERTIFICATE-----"
	c := "-----BEGIN CERTIFICATE-----\nBAUG\n-----END CERTIFICATE-----\n"
	if !samePEM(a, b) {
		t.Error("same blocks with other whitespace should match")
	}
	if samePEM(a, c) || samePEM(a, a+c) || samePEM("", "") {
		t.Error("different or empty PEM should not match")
	}
}
