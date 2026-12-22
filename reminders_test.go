package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trevorphillipscoding/puffsy-sdk/puffsy"
	"github.com/trevorphillipscoding/puffsy-sdk/sdktest"
)

const (
	ada puffsy.ID = 42
	bob puffsy.ID = 43
)

// reminders is the Module in a Server whose default channel still exists
// when reminders come due.
func reminders(t *testing.T) *sdktest.Host {
	t.Helper()
	h := sdktest.New(t, Module)
	h.AddChannel(sdktest.DefaultChannelID)
	return h
}

// remind has member run /remind me with when, and send the form it opens
// with text. It returns what came of sending the form.
func remind(t *testing.T, h *sdktest.Host, member puffsy.ID, when, text string, args ...sdktest.Arg) sdktest.Result {
	t.Helper()
	args = append([]sdktest.Arg{sdktest.AsMember(member, "member")}, args...)
	r := h.Run("me", append([]sdktest.Arg{sdktest.String("when", when)}, args...)...)
	if r.Err != nil || r.Modal == nil {
		t.Fatalf("/remind me when:%q gave %+v, want the form", when, r)
	}
	return h.Submit(r.Modal.CustomID, map[string]string{"text": text}, args...)
}

// set is remind for a reminder that must be accepted.
func set(t *testing.T, h *sdktest.Host, member puffsy.ID, when, text string, args ...sdktest.Arg) {
	t.Helper()
	r := remind(t, h, member, when, text, args...)
	if r.Err != nil || !r.Reply.Ephemeral || !strings.HasPrefix(r.Reply.Content, "I'll remind you ") {
		t.Fatalf("setting a reminder %q for %q gave %+v", text, when, r)
	}
}

// at is how a reply or list shows a time: Discord's relative timestamp.
func at(t time.Time) string { return fmt.Sprintf("<t:%d:R>", t.Unix()) }

func TestAReminderIsPostedInTheChannelWhenItsTimeComes(t *testing.T) {
	h := reminders(t)
	due := h.Now().Add(3 * time.Hour)

	r := remind(t, h, ada, "in 3 hours", "stretch")
	if want := (sdktest.Reply{Content: "I'll remind you " + at(due) + ": stretch", Ephemeral: true}); r.Err != nil || r.Reply != want {
		t.Fatalf("sending the form gave %+v, want the reply %+v", r, want)
	}

	if rs := h.TimePasses(3*time.Hour - time.Minute); len(rs) != 0 {
		t.Fatalf("got %+v before the reminder's time", rs)
	}
	rs := h.TimePasses(time.Minute)
	want := sdktest.Message{ChannelID: sdktest.DefaultChannelID, Content: "⏰ <@42>, you asked me to remind you: stretch"}
	if len(rs) != 1 || rs[0].Err != nil || len(rs[0].Messages) != 1 || rs[0].Messages[0] != want {
		t.Fatalf("when it came due got %+v, want only %+v", rs, want)
	}
	if rs := h.TimePasses(48 * time.Hour); len(rs) != 0 {
		t.Fatalf("got %+v after the reminder was posted, want nothing more", rs)
	}
}

func TestTheCommandOpensAFormForTheText(t *testing.T) {
	h := reminders(t)

	r := h.Run("me", sdktest.String("when", "10m"))

	if r.Err != nil || r.Replied || r.Modal == nil {
		t.Fatalf("got %+v, want only the form", r)
	}
	if in := r.Modal.Inputs; len(in) != 1 || in[0].CustomID != "text" || !in[0].Required || in[0].Style != puffsy.ParagraphInput {
		t.Fatalf("the form has inputs %+v, want one required paragraph for the text", in)
	}
}

func TestAReminderIsPostedInTheChannelItWasSetIn(t *testing.T) {
	h := reminders(t)
	const kitchen puffsy.ID = 77
	h.AddChannel(kitchen)

	set(t, h, ada, "1h", "the oven", sdktest.InChannel(kitchen))

	rs := h.TimePasses(time.Hour)
	if len(rs) != 1 || len(rs[0].Messages) != 1 || rs[0].Messages[0].ChannelID != kitchen {
		t.Fatalf("got %+v, want the reminder in the kitchen", rs)
	}
}

func TestTheTimeIsCountedFromWhenTheFormIsSent(t *testing.T) {
	h := reminders(t)
	r := h.Run("me", sdktest.String("when", "1h"), sdktest.AsMember(ada, "ada"))
	h.TimePasses(10 * time.Minute)

	h.Submit(r.Modal.CustomID, map[string]string{"text": "tea"}, sdktest.AsMember(ada, "ada"))

	if rs := h.TimePasses(time.Hour - time.Second); len(rs) != 0 {
		t.Fatalf("got %+v an hour after running the Command, want the reminder an hour after the form", rs)
	}
	if rs := h.TimePasses(time.Second); len(rs) != 1 || len(rs[0].Messages) != 1 {
		t.Fatalf("got %+v an hour after sending the form, want the reminder", rs)
	}
}

func TestWhenAcceptsCommonWaysOfWritingATime(t *testing.T) {
	for when, d := range map[string]time.Duration{
		"10m":            10 * time.Minute,
		"10 min":         10 * time.Minute,
		"in 90 minutes":  90 * time.Minute,
		"2h":             2 * time.Hour,
		"in 1 hour":      time.Hour,
		"1h30m":          90 * time.Minute,
		"1 hour 30 mins": 90 * time.Minute,
		"In 3 Days":      72 * time.Hour,
		"tomorrow":       24 * time.Hour,
		"1w":             7 * 24 * time.Hour,
		"2 weeks":        14 * 24 * time.Hour,
		"52 weeks":       52 * 7 * 24 * time.Hour,
		"365 days":       365 * 24 * time.Hour,
	} {
		t.Run(when, func(t *testing.T) {
			h := reminders(t)
			r := remind(t, h, ada, when, "x")
			if want := "I'll remind you " + at(h.Now().Add(d)) + ": x"; r.Reply.Content != want {
				t.Fatalf("got %+v, want %q", r, want)
			}
		})
	}
}

func TestATimeItCanNotUseIsRefusedBeforeTheForm(t *testing.T) {
	for when, want := range map[string]string{
		"someday":   "I couldn't read that time.",
		"3":         "I couldn't read that time.",
		"in hours":  "I couldn't read that time.",
		"0 minutes": "That's not in the future.",
		"366 days":  "I can only remind you up to a year ahead.",
		"60 weeks":  "I can only remind you up to a year ahead.",
	} {
		t.Run(when, func(t *testing.T) {
			h := reminders(t)
			r := h.Run("me", sdktest.String("when", when))
			if r.Err != nil || r.Modal != nil || !r.Reply.Ephemeral || !strings.HasPrefix(r.Reply.Content, want) {
				t.Fatalf("got %+v, want only a private reply starting %q", r, want)
			}
		})
	}
}

func TestAnEmptyTextIsRefused(t *testing.T) {
	h := reminders(t)

	r := remind(t, h, ada, "1h", "   ")

	if r.Err != nil || !r.Reply.Ephemeral || r.Reply.Content != "A reminder needs some text." {
		t.Fatalf("got %+v, want a private refusal", r)
	}
	if rs := h.TimePasses(2 * time.Hour); len(rs) != 0 {
		t.Fatalf("got %+v, want no reminder", rs)
	}
}

func TestMentionsInTheTextCanNotPingEveryone(t *testing.T) {
	h := reminders(t)
	set(t, h, ada, "1h", "@everyone party")

	rs := h.TimePasses(time.Hour)

	if len(rs) != 1 || len(rs[0].Messages) != 1 || rs[0].Messages[0].MentionEveryone() {
		t.Fatalf("got %+v, want a reminder that pings only its member", rs)
	}
}

// names are the names of choices.
func names(cs []puffsy.Choice) []string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Name)
	}
	return out
}

func TestAutocompleteSuggestsCommonTimes(t *testing.T) {
	h := reminders(t)

	s := h.Autocomplete("me", "when", "")

	want := []string{"in 10 minutes", "in 30 minutes", "in 1 hour", "in 3 hours", "tomorrow", "in 1 week"}
	if s.Err != nil || !slices.Equal(names(s.Choices), want) {
		t.Fatalf("got %+v, want %q", s, want)
	}
	for _, c := range s.Choices {
		if r := h.Run("me", sdktest.String("when", c.String)); r.Modal == nil {
			t.Errorf("picking %q (%q) gave %+v, want the form", c.Name, c.String, r)
		}
	}
}

func TestAutocompleteOffersEachUnitForANumber(t *testing.T) {
	h := reminders(t)

	if s := h.Autocomplete("me", "when", "45"); !slices.Equal(names(s.Choices), []string{"in 45 minutes", "in 45 hours", "in 45 days", "in 45 weeks"}) {
		t.Fatalf("for 45 got %+v", s)
	}
	if s := h.Autocomplete("me", "when", "1"); !slices.Equal(names(s.Choices), []string{"in 1 minute", "in 1 hour", "in 1 day", "in 1 week"}) {
		t.Fatalf("for 1 got %+v", s)
	}
	if s := h.Autocomplete("me", "when", "400"); !slices.Equal(names(s.Choices), []string{"in 400 minutes", "in 400 hours"}) {
		t.Fatalf("for 400 got %+v, want only the units within a year", s)
	}
}

func TestAutocompleteFollowsWhatIsTyped(t *testing.T) {
	h := reminders(t)

	if s := h.Autocomplete("me", "when", "tom"); !slices.Equal(names(s.Choices), []string{"tomorrow"}) {
		t.Fatalf("for tom got %+v", s)
	}
	s := h.Autocomplete("me", "when", "2h 15m")
	if len(s.Choices) == 0 || s.Choices[0].Name != "in 2 hours 15 minutes" {
		t.Fatalf("for 2h 15m got %+v, want the time it reads first", s)
	}
	if r := remind(t, h, ada, s.Choices[0].String, "x"); r.Reply.Content != "I'll remind you "+at(h.Now().Add(135*time.Minute))+": x" {
		t.Fatalf("picking it gave %+v", r)
	}
	if s := h.Autocomplete("me", "when", "xyz"); s.Err != nil || len(s.Choices) != 0 {
		t.Fatalf("for xyz got %+v, want no suggestions", s)
	}
}

// list runs /remind list as member and checks the reply is private.
func list(t *testing.T, h *sdktest.Host, member puffsy.ID) sdktest.Reply {
	t.Helper()
	r := h.Run("list", sdktest.AsMember(member, "member"))
	if r.Err != nil || !r.Reply.Ephemeral {
		t.Fatalf("/remind list gave %+v, want a private reply", r)
	}
	return r.Reply
}

// buttons are the labels and custom IDs of the buttons on a message, in
// order.
func buttons(rows []puffsy.ActionRow) (labels, ids []string) {
	for _, row := range rows {
		for _, b := range row.Buttons {
			labels = append(labels, b.Label)
			ids = append(ids, b.CustomID)
		}
	}
	return labels, ids
}

func TestTheListShowsTheMembersOwnRemindersSoonestFirst(t *testing.T) {
	h := reminders(t)
	start := h.Now()
	set(t, h, ada, "3h", "later")
	set(t, h, bob, "2h", "bob's")
	set(t, h, ada, "1h", "sooner")

	got := list(t, h, ada)

	if want := "Your reminders:\n1. " + at(start.Add(time.Hour)) + ": sooner\n2. " + at(start.Add(3*time.Hour)) + ": later"; got.Content != want {
		t.Fatalf("the list reads %q, want %q", got.Content, want)
	}
	if labels, _ := buttons(got.Components()); !slices.Equal(labels, []string{"Cancel 1", "Cancel 2"}) {
		t.Fatalf("the list has buttons %q, want one to cancel each", labels)
	}
}

func TestTheListDropsRemindersOnceTheyArePosted(t *testing.T) {
	h := reminders(t)
	set(t, h, ada, "1h", "sooner")
	set(t, h, ada, "3h", "later")

	h.TimePasses(2 * time.Hour)

	if got := list(t, h, ada); !strings.HasSuffix(got.Content, ": later") || strings.Contains(got.Content, "sooner") {
		t.Fatalf("the list reads %q, want only the later reminder", got.Content)
	}
}

func TestTheListShortensLongTexts(t *testing.T) {
	h := reminders(t)
	set(t, h, ada, "1h", "first line\n"+strings.Repeat("a", 100))

	got := list(t, h, ada)

	if want := ": first line " + strings.Repeat("a", 38) + "…"; !strings.HasSuffix(got.Content, want) {
		t.Fatalf("the list reads %q, want it to end %q", got.Content, want)
	}
}

func TestAMemberWithoutRemindersIsToldHowToSetOne(t *testing.T) {
	h := reminders(t)

	got := list(t, h, ada)

	if got.Content != "You have no reminders. Set one with /remind me." || len(got.Components()) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestCancellingFromTheListStopsTheReminderAndUpdatesTheList(t *testing.T) {
	h := reminders(t)
	start := h.Now()
	set(t, h, ada, "1h", "sooner")
	set(t, h, ada, "3h", "later")
	_, ids := buttons(list(t, h, ada).Components())

	r := h.Press(ids[0], sdktest.AsMember(ada, "ada"))

	if want := "Your reminders:\n1. " + at(start.Add(3*time.Hour)) + ": later"; r.Err != nil || !r.Edited || r.Edit.Content != want {
		t.Fatalf("pressing Cancel 1 gave %+v, want the list edited to %q", r, want)
	}
	if labels, _ := buttons(r.Edit.Components()); !slices.Equal(labels, []string{"Cancel 1"}) {
		t.Fatalf("the edited list has buttons %q", labels)
	}
	rs := h.TimePasses(4 * time.Hour)
	if len(rs) != 1 || len(rs[0].Messages) != 1 || !strings.HasSuffix(rs[0].Messages[0].Content, ": later") {
		t.Fatalf("got %+v, want only the later reminder posted", rs)
	}
}

func TestCancellingTheLastReminderLeavesNoButtons(t *testing.T) {
	h := reminders(t)
	set(t, h, ada, "1h", "only")
	_, ids := buttons(list(t, h, ada).Components())

	r := h.Press(ids[0], sdktest.AsMember(ada, "ada"))

	if !r.Edited || r.Edit.Content != "You have no reminders. Set one with /remind me." || len(r.Edit.Components()) != 0 {
		t.Fatalf("got %+v", r)
	}
	if rs := h.TimePasses(2 * time.Hour); len(rs) != 0 {
		t.Fatalf("got %+v, want nothing posted", rs)
	}
}

func TestCancellingAReminderThatWasAlreadyPostedJustRefreshesTheList(t *testing.T) {
	h := reminders(t)
	set(t, h, ada, "1h", "sooner")
	set(t, h, ada, "3h", "later")
	_, ids := buttons(list(t, h, ada).Components())
	h.TimePasses(2 * time.Hour)

	r := h.Press(ids[0], sdktest.AsMember(ada, "ada"))

	if !r.Edited || !strings.HasPrefix(r.Edit.Content, "Your reminders:\n1. ") || !strings.HasSuffix(r.Edit.Content, ": later") {
		t.Fatalf("got %+v, want the list as it is now", r)
	}
	if rs := h.TimePasses(2 * time.Hour); len(rs) != 1 {
		t.Fatalf("got %+v, want the later reminder still posted", rs)
	}
}

func TestAMemberCanNotCancelSomeoneElsesReminder(t *testing.T) {
	h := reminders(t)
	set(t, h, ada, "1h", "ada's")
	_, ids := buttons(list(t, h, ada).Components())

	r := h.Press(ids[0], sdktest.AsMember(bob, "bob"))

	if want := (sdktest.Reply{Content: "That isn't your reminder.", Ephemeral: true}); r.Edited || r.Reply != want {
		t.Fatalf("got %+v, want %+v", r, want)
	}
	if rs := h.TimePasses(time.Hour); len(rs) != 1 {
		t.Fatalf("got %+v, want ada's reminder still posted", rs)
	}
}

func TestAMemberMayHave25RemindersWaiting(t *testing.T) {
	h := reminders(t)
	for n := 1; n <= 25; n++ {
		set(t, h, ada, fmt.Sprintf("%dm", n), fmt.Sprint("number ", n))
	}

	want := sdktest.Reply{Content: "You already have 25 reminders waiting. Cancel one with /remind list first.", Ephemeral: true}
	if r := h.Run("me", sdktest.String("when", "1h"), sdktest.AsMember(ada, "ada")); r.Modal != nil || r.Reply != want {
		t.Fatalf("a 26th /remind me gave %+v, want %+v", r, want)
	}
	labels, _ := buttons(list(t, h, ada).Components())
	if len(labels) != 25 || labels[24] != "Cancel 25" {
		t.Fatalf("the list has buttons %q, want 25", labels)
	}
	set(t, h, bob, "1h", "bob's own") // the limit is each member's
}

func TestTheLimitIsCheckedAgainWhenTheFormIsSent(t *testing.T) {
	h := reminders(t)
	for n := 1; n <= 24; n++ {
		set(t, h, ada, fmt.Sprintf("%dm", n), "x")
	}
	first := h.Run("me", sdktest.String("when", "1h"), sdktest.AsMember(ada, "ada"))
	second := h.Run("me", sdktest.String("when", "2h"), sdktest.AsMember(ada, "ada"))
	h.Submit(first.Modal.CustomID, map[string]string{"text": "25th"}, sdktest.AsMember(ada, "ada"))

	r := h.Submit(second.Modal.CustomID, map[string]string{"text": "26th"}, sdktest.AsMember(ada, "ada"))

	if !strings.HasPrefix(r.Reply.Content, "You already have 25 reminders waiting.") {
		t.Fatalf("got %+v, want the limit", r)
	}
}

func TestAServerWithTooManyRemindersWaitingSaysSo(t *testing.T) {
	h := reminders(t)
	for m := range 40 { // 40 members with 25 each fill the Server's 1000 Timers
		for n := 1; n <= 25; n++ {
			set(t, h, puffsy.ID(100+m), fmt.Sprintf("%dm", n), "x")
		}
	}

	r := remind(t, h, ada, "1h", "one too many")

	if want := (sdktest.Reply{Content: "This Server has too many reminders waiting. Try again once some have been posted.", Ephemeral: true}); r.Err != nil || r.Reply != want {
		t.Fatalf("got %+v, want %+v", r, want)
	}
	if got := list(t, h, ada); !strings.HasPrefix(got.Content, "You have no reminders.") {
		t.Fatalf("ada's list reads %q, want the refused reminder not kept", got.Content)
	}
}

func TestAReminderPuffsyIsTooBusyToPostIsTriedAgain(t *testing.T) {
	h := reminders(t)
	set(t, h, ada, "1h", "stretch")
	h.ForceBusy(1)

	rs := h.TimePasses(time.Hour + 5*time.Minute)

	if len(rs) != 2 || len(rs[0].Messages) != 0 || len(rs[1].Messages) != 1 || !rs[1].At.Equal(rs[0].At.Add(5*time.Minute)) {
		t.Fatalf("got %+v, want the reminder posted 5 minutes after puffsy was busy", rs)
	}
}

// missed sets a reminder in a channel the Server no longer has by the time
// it comes due, so it can't be posted.
func missed(t *testing.T, h *sdktest.Host, member puffsy.ID, when, text string) {
	t.Helper()
	set(t, h, member, when, text, sdktest.InChannel(99))
}

func TestAReminderThatCouldNotBePostedIsListedAsMissed(t *testing.T) {
	h := reminders(t)
	due := h.Now().Add(time.Hour)
	missed(t, h, ada, "1h", "stretch")

	rs := h.TimePasses(time.Hour)
	if len(rs) != 1 || rs[0].Err == nil || len(rs[0].Messages) != 0 {
		t.Fatalf("got %+v, want posting to fail", rs)
	}

	got := list(t, h, ada)
	if want := fmt.Sprintf("Your reminders:\n1. missed, was due <t:%d:f>: stretch", due.Unix()); got.Content != want {
		t.Fatalf("the list reads %q, want %q", got.Content, want)
	}
	_, ids := buttons(got.Components())
	if r := h.Press(ids[0], sdktest.AsMember(ada, "ada")); !strings.HasPrefix(r.Edit.Content, "You have no reminders.") {
		t.Fatalf("cancelling the missed reminder gave %+v", r)
	}
}

func TestPruningClearsRemindersMissedMoreThanAWeekAgo(t *testing.T) {
	h := reminders(t)
	for m := range 6 { // more than one step's worth
		for n := 1; n <= 25; n++ {
			missed(t, h, puffsy.ID(100+m), fmt.Sprintf("%dm", n), "old")
		}
	}
	h.TimePasses(6 * 24 * time.Hour)
	missed(t, h, ada, "1m", "recent")
	set(t, h, bob, "30 days", "upcoming")
	h.TimePasses(24*time.Hour + 30*time.Minute)

	if r := h.Fire("prune", h.Now()); r.Err != nil {
		t.Fatalf("the daily prune failed: %v", r.Err)
	}
	steps := h.TimePasses(0)

	if len(steps) < 2 {
		t.Fatalf("pruning ran %d steps, want it split over several", len(steps))
	}
	for _, s := range steps {
		if s.Err != nil || !strings.HasPrefix(s.Key, "batch:") {
			t.Fatalf("pruning step %+v failed", s)
		}
	}
	for m := range 6 {
		if got := list(t, h, puffsy.ID(100+m)); !strings.HasPrefix(got.Content, "You have no reminders.") {
			t.Fatalf("member %d's list reads %q, want the old missed reminders gone", 100+m, got.Content)
		}
	}
	if got := list(t, h, ada); !strings.HasSuffix(got.Content, ": recent") {
		t.Fatalf("ada's list reads %q, want the recently missed reminder kept", got.Content)
	}
	if got := list(t, h, bob); !strings.HasSuffix(got.Content, ": upcoming") {
		t.Fatalf("bob's list reads %q, want the upcoming reminder kept", got.Content)
	}
}
