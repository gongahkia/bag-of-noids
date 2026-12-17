package jobs

import "testing"

func TestNewMailWatchMayCoverTheWholeInbox(t *testing.T) {
	for _, trigger := range []AccountTrigger{{Kind: "new_mail", Connection: "gmail"}, {Kind: "new_mail", Connection: "gmail", Sender: "boss@example.com"}} {
		if err := trigger.Validate(); err != nil {
			t.Fatalf("%+v: %v", trigger, err)
		}
	}
	for _, trigger := range []AccountTrigger{{Kind: "new_mail", Connection: "gmail", Sender: "not an address"}, {Kind: "reply_by", Connection: "gmail"}, {Kind: "new_task", Connection: "todo", Resource: "p", Sender: "a@b.co"}} {
		if trigger.Validate() == nil {
			t.Fatalf("%+v should be rejected", trigger)
		}
	}
}

func TestSubscriptionTriggerToolMustMatchTheKind(t *testing.T) {
	good := AccountTrigger{Kind: "new_mail", Connection: "gmail", Tool: "gmail.search_email_ids"}
	if err := good.Validate(); err != nil || good.Operation() != "read" {
		t.Fatalf("%v %q", err, good.Operation())
	}
	for _, trigger := range []AccountTrigger{
		{Kind: "new_mail", Connection: "gmail", Tool: "gmail.send_email"},
		{Kind: "before_meeting", Connection: "cal", Resource: "primary", Minutes: 10, Tool: "gmail.search_email_ids"},
		{Kind: "new_task", Connection: "todo", Resource: "p", Tool: "gmail.search_email_ids"},
	} {
		if trigger.Validate() == nil {
			t.Fatalf("%+v should be rejected", trigger)
		}
	}
}
