package notify

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
)

// The fake provider's /dev/sms lists what it sent, newest first, optionally for one mobile.
func TestFakeSenderServesSentMessages(t *testing.T) {
	f := &FakeSender{}
	for _, m := range []FakeSMS{{To: "+21620123456", Text: "first"}, {To: "+21622456781", Text: "other"}, {To: "+21620123456", Text: "second"}} {
		if id, err := f.Send(context.Background(), m.To, m.Text, "sms-1"); err != nil || id == "" {
			t.Fatalf("Send = %q, %v", id, err)
		}
	}
	rec := httptest.NewRecorder()
	f.ServeHTTP(rec, httptest.NewRequest("GET", "/dev/sms?to=%2B21620123456", nil))
	var got []FakeSMS
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Text != "second" || got[1].Text != "first" {
		t.Fatalf("/dev/sms?to= = %+v, want second then first", got)
	}
}
