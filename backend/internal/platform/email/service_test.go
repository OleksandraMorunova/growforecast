package email

import (
	"errors"
	"net/textproto"
	"testing"
)

func TestSMTPErrorClassification(t *testing.T) {
	if !IsPermanent(classify("recipient", &textproto.Error{Code: 550, Msg: "rejected"})) {
		t.Fatal("550 should be permanent")
	}
	if IsPermanent(classify("provider", &textproto.Error{Code: 451, Msg: "try later"})) {
		t.Fatal("451 should be retryable")
	}
	if IsPermanent(errors.New("timeout")) {
		t.Fatal("network errors should be retryable")
	}
}
