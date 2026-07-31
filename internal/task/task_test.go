package task

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/hibiken/asynq"
)

func TestNewMux(t *testing.T) {
	mux := NewMux()
	if mux == nil {
		t.Fatal("NewMux() = nil")
	}
}

func TestNewServer(t *testing.T) {
	server := NewServer("localhost:6379", "", 0)
	if server == nil {
		t.Fatal("NewServer() = nil")
	}
}

type fakeMailer struct{ got map[string]string }

func (f *fakeMailer) Send(to, subject, html string) error {
	f.got = map[string]string{"to": to, "subject": subject, "html": html}
	return nil
}

func TestSendMailPayloadRoundTrip(t *testing.T) {
	payload, err := json.Marshal(SendMailPayload{To: "a@b.com", Subject: "s", HTML: "<p>h</p>"})
	if err != nil {
		t.Fatal(err)
	}
	var p SendMailPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		t.Fatal(err)
	}
	if p.To != "a@b.com" || p.Subject != "s" || p.HTML != "<p>h</p>" {
		t.Errorf("payload roundtrip 失败: %+v", p)
	}
}

func TestHandleSendMail(t *testing.T) {
	payload, _ := json.Marshal(SendMailPayload{To: "a@b.com", Subject: "hi", HTML: "<p>x</p>"})
	mailer := &fakeMailer{}
	handler := HandleSendMail(mailer)
	if err := handler(context.Background(), asynq.NewTask(TypeSendMail, payload)); err != nil {
		t.Fatalf("HandleSendMail() error = %v", err)
	}
	if mailer.got["to"] != "a@b.com" || mailer.got["subject"] != "hi" {
		t.Errorf("mailer 未收到正确参数: %v", mailer.got)
	}
}

func TestEnqueueSendMailRejectsEmpty(t *testing.T) {
	if err := EnqueueSendMail(nil, "", "", ""); err == nil {
		t.Error("空收件人应返回错误")
	}
	if !strings.Contains(EnqueueSendMail(nil, "a@b.com", "", "").Error(), "nil") {
		t.Error("nil client 应返回包含 nil 的错误")
	}
}

func TestCreateNotificationPayloadRoundTrip(t *testing.T) {
	p := CreateNotificationPayload{RecipientID: 1, ActorID: 2, Type: "reply", RefType: "thread", RefID: 9}
	b, _ := json.Marshal(p)
	var p2 CreateNotificationPayload
	if err := json.Unmarshal(b, &p2); err != nil {
		t.Fatal(err)
	}
	if p2.RecipientID != 1 || p2.Type != "reply" || p2.RefID != 9 {
		t.Errorf("roundtrip 失败: %+v", p2)
	}
}
