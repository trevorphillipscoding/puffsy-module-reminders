// Command reminders is a puffsy Module that reminds members of things.
// /remind me asks when, with suggestions while the member types, and opens
// a form for the text; a Timer posts the reminder in the same channel when
// it comes due. /remind list shows the member their reminders, privately,
// with a button to cancel each. A daily batch clears reminders that were
// missed long ago. On the Dashboard, the Reminders Page lists the Server's
// upcoming reminders for its Server Admins, and the Reminder Page changes
// or deletes one.
package main

import (
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/trevorphillipscoding/puffsy-sdk/puffsy"
)

// Module is this Module's manifest and handlers. puffsy reads the manifest
// from the built .wasm; the tests load the same value through sdktest.
var Module = &puffsy.Module{
	Command: puffsy.Command{
		Name:        "remind",
		Description: "Reminders",
		Subcommands: []puffsy.Subcommand{{
			Name:        "me",
			Description: "Set a reminder",
			Options: []puffsy.Option{{
				Name:         "when",
				Description:  "When to remind you, such as in 3 hours or tomorrow",
				Type:         puffsy.String,
				Required:     true,
				Autocomplete: suggestTimes,
			}},
			Handler: openForm,
		}, {
			Name:        "list",
			Description: "List your reminders, and cancel them",
			Handler:     showList,
		}},
	},
	Capabilities: []puffsy.Capability{puffsy.SendMessages},
	Collections: []puffsy.Collection{{
		// reminders holds one document per reminder, by its ID: the member
		// it's for, the channel to post it in, its text, and when it's
		// due, in Unix seconds. A reminder's document is deleted once it's
		// posted or cancelled, so one whose time has passed was missed.
		Name: "reminders",
		Indexes: []puffsy.Index{
			{Field: "member", Type: puffsy.StringField},
			{Field: "due", Type: puffsy.IntField},
		},
		MemberFields: []string{"member"},
	}, {
		// sequence holds one document, "reminders", whose n counts the
		// reminders ever set in the Server, to give each its ID.
		Name: "sequence",
	}},
	Schedules: []puffsy.Schedule{
		{Name: "prune", When: puffsy.Daily(puffsy.At(3, 0)), Handler: prune},
	},
	Pages: []puffsy.Page{
		{Name: "reminders", Title: "Reminders", Handler: showReminders},
		{Name: "reminder", Title: "Reminder", Unlisted: true, Handler: showReminder, Submit: changeReminder},
	},
	OnModal:     setReminder,
	OnComponent: cancel,
	OnTimer:     post,
	OnBatch:     pruneStep,
}

const (
	// maxWaiting is the most reminders a member may have at once, which is
	// also the most buttons a message holds.
	maxWaiting = 25
	// maxText is the most characters a reminder's text may have.
	maxText = 1000
	// maxAhead is how far ahead a reminder may be, within puffsy's year for
	// Timers.
	maxAhead = 365 * 24 * time.Hour
	// retryAfter is how long a reminder puffsy was too busy to post waits
	// before it's tried again, and retryFor how long after its time it's
	// still tried.
	retryAfter = 5 * time.Minute
	retryFor   = 24 * time.Hour
	// keepMissed is how long a missed reminder stays listed before the
	// daily prune clears it.
	keepMissed = 7 * 24 * time.Hour
)

// The custom IDs this Module gives its forms and buttons, and the key
// prefix of its reminders' Timers. Each is followed by a reminder's ID, or
// for a form, how many seconds ahead the reminder is.
const (
	formPrefix   = "new:"
	cancelPrefix = "cancel:"
	timerPrefix  = "remind:"
)

const noReminders = "You have no reminders. Set one with /remind me."

// openForm checks when, and opens the form for the reminder's text. The
// form carries how far ahead the reminder is, counted from when it's sent.
func openForm(i *puffsy.Interaction) error {
	when, _ := i.String("when")
	ahead, problem := readAhead(when)
	if problem != "" {
		return i.ReplyEphemeral(problem)
	}
	if full, err := hasMaxWaiting(i.Collection("reminders"), i.Member.ID); err != nil || full {
		if err != nil {
			return err
		}
		return i.ReplyEphemeral(tooMany)
	}
	return i.OpenModal(puffsy.Modal{
		CustomID: formPrefix + strconv.FormatInt(int64(ahead/time.Second), 10),
		Title:    "New reminder",
		Inputs: []puffsy.TextInput{{
			CustomID:    "text",
			Label:       "What should I remind you of?",
			Description: "I'll post it in this channel " + describe(ahead) + ".",
			Style:       puffsy.ParagraphInput,
			Required:    true,
			MaxLength:   maxText,
		}},
	})
}

const (
	tooMany       = "You already have 25 reminders waiting. Cancel one with /remind list first."
	serverTooMany = "This Server has too many reminders waiting. Try again once some have been posted."
	needsSomeText = "A reminder needs some text."
)

// textProblem is what's wrong with a reminder's text, already trimmed, or
// "": a member's form and a Server Admin's both keep these rules.
func textProblem(text string) string {
	switch n := utf8.RuneCountInString(text); {
	case n == 0:
		return needsSomeText
	case n > maxText:
		return "A reminder can be at most " + strconv.Itoa(maxText) + " characters. This is " + strconv.Itoa(n) + "."
	}
	return ""
}

// readAhead reads when as a time ahead, or says what's wrong with it.
func readAhead(when string) (time.Duration, string) {
	ahead, ok := parseAhead(when)
	switch {
	case !ok:
		return 0, "I couldn't read that time. Try something like in 10 minutes, 2h, 1h30m, tomorrow or in 3 days."
	case ahead <= 0:
		return 0, "That's not in the future. Try something like in 10 minutes."
	case ahead > maxAhead:
		return 0, "I can only remind you up to a year ahead."
	}
	return ahead, ""
}

// hasMaxWaiting reports whether member has as many reminders as they may.
func hasMaxWaiting(reminders *puffsy.Documents, member puffsy.ID) (bool, error) {
	docs, err := reminders.Query(puffsy.ByMember("member").Equals(member).Limit(maxWaiting))
	return len(docs) >= maxWaiting, err
}

// setReminder sets the reminder a member's form describes: a document for
// it, and a Timer that posts it.
func setReminder(s *puffsy.ModalSubmit) error {
	secs, ok := strings.CutPrefix(s.CustomID, formPrefix)
	n, err := strconv.ParseInt(secs, 10, 64)
	if !ok || err != nil {
		return s.ReplyEphemeral("That form is from an earlier Release of reminders. Run /remind me again.")
	}
	text := strings.TrimSpace(s.Values["text"])
	if problem := textProblem(text); problem != "" {
		return s.ReplyEphemeral(problem)
	}
	reminders := s.Collection("reminders")
	if full, err := hasMaxWaiting(reminders, s.Member.ID); err != nil || full {
		if err != nil {
			return err
		}
		return s.ReplyEphemeral(tooMany)
	}
	seq, err := s.Collection("sequence").Increment("reminders", "n", 1)
	if err != nil {
		return err
	}
	id := "r" + strconv.FormatInt(seq, 36)
	due := s.Now().Add(time.Duration(n) * time.Second)
	// The Timer first: if the document can't be stored after it, the
	// Timer finds nothing to post.
	if err := s.SetTimer(timerPrefix+id, due, ""); err != nil {
		if puffsy.IsCode(err, puffsy.CodeTooManyTimers) {
			return s.ReplyEphemeral(serverTooMany)
		}
		return err
	}
	doc := puffsy.NewDocument(id)
	doc.SetMember("member", s.Member.ID)
	doc.SetInt("channel", int64(s.ChannelID))
	doc.SetString("text", text)
	doc.SetInt("due", due.Unix())
	if err := reminders.Put(doc); err != nil {
		return err
	}
	return s.ReplyEphemeral("I'll remind you " + relative(due) + ": " + text)
}

// post posts a reminder that came due, and forgets it. One that was
// cancelled, or already posted, has no document and posts nothing. When
// puffsy is too busy, or the Install's messages Budget is used up, it's
// tried again a little later, for up to a day. One that still can't be
// posted stays listed as missed.
func post(t *puffsy.Timer) error {
	id, ok := strings.CutPrefix(t.Key, timerPrefix)
	if !ok {
		return nil
	}
	reminders := t.Collection("reminders")
	doc, err := reminders.Get(id)
	if err != nil || doc.Revision == 0 {
		return err
	}
	member, _ := doc.Member("member")
	channel, _ := doc.Int("channel")
	text, _ := doc.String("text")
	due, _ := doc.Int("due")
	_, err = t.SendMessage(puffsy.ID(channel), "⏰ "+puffsy.Mention(member)+", you asked me to remind you: "+text)
	if puffsy.IsCode(err, puffsy.CodeBusy) || puffsy.IsCode(err, puffsy.CodeOverBudget) {
		if now := t.Now(); now.Before(time.Unix(due, 0).Add(retryFor)) {
			return t.SetTimer(t.Key, now.Add(retryAfter), "")
		}
	}
	if err != nil {
		return err
	}
	return reminders.Delete(id)
}

// showList shows the member their reminders.
func showList(i *puffsy.Interaction) error {
	msg, err := listFor(i.Collection("reminders"), i.Member.ID, i.Now())
	if err != nil {
		return err
	}
	return i.ReplyEphemeralWith(msg)
}

// cancel cancels the reminder whose button the member pressed, and shows
// their list as it now is.
func cancel(c *puffsy.ComponentInteraction) error {
	id, ok := strings.CutPrefix(c.CustomID, cancelPrefix)
	if !ok {
		return c.ReplyEphemeral("That button is from an earlier Release of reminders. Run /remind list again.")
	}
	reminders := c.Collection("reminders")
	doc, err := reminders.Get(id)
	if err != nil {
		return err
	}
	if doc.Revision != 0 {
		if member, _ := doc.Member("member"); member != c.Member.ID {
			return c.ReplyEphemeral("That isn't your reminder.")
		}
		if err := c.CancelTimer(timerPrefix + id); err != nil {
			return err
		}
		if err := reminders.Delete(id); err != nil {
			return err
		}
	}
	msg, err := listFor(reminders, c.Member.ID, c.Now())
	if err != nil {
		return err
	}
	return c.Edit(msg)
}

// listFor is member's list of reminders, soonest first, with a button to
// cancel each.
func listFor(reminders *puffsy.Documents, member puffsy.ID, now time.Time) (puffsy.Message, error) {
	docs, err := reminders.Query(puffsy.ByMember("member").Equals(member).Limit(maxWaiting))
	if err != nil || len(docs) == 0 {
		return puffsy.Message{Content: noReminders}, err
	}
	sortByDue(docs)
	text := "Your reminders:"
	var rows []puffsy.ActionRow
	for n, doc := range docs {
		due, _ := doc.Int("due")
		body, _ := doc.String("text")
		when := relative(time.Unix(due, 0))
		if due <= now.Unix() {
			when = "missed, was due <t:" + strconv.FormatInt(due, 10) + ":f>"
		}
		number := strconv.Itoa(n + 1)
		text += "\n" + number + ". " + when + ": " + shorten(body)
		if n%5 == 0 {
			rows = append(rows, puffsy.ActionRow{})
		}
		row := &rows[len(rows)-1]
		row.Buttons = append(row.Buttons, puffsy.Button{Label: "Cancel " + number, CustomID: cancelPrefix + doc.ID})
	}
	return puffsy.Message{Content: text, Components: rows}, nil
}

// sortByDue sorts docs by when they're due, soonest first, and by ID among
// those due at once. There are at most 25.
func sortByDue(docs []*puffsy.Document) {
	before := func(a, b *puffsy.Document) bool {
		x, _ := a.Int("due")
		y, _ := b.Int("due")
		return x < y || (x == y && a.ID < b.ID)
	}
	for i := 1; i < len(docs); i++ {
		for j := i; j > 0 && before(docs[j], docs[j-1]); j-- {
			docs[j], docs[j-1] = docs[j-1], docs[j]
		}
	}
}

// shortLength is the most characters of a reminder's text the list shows.
const shortLength = 50

// shorten is text on one line, cut to shortLength characters.
func shorten(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(text) <= shortLength {
		return text
	}
	return string([]rune(text)[:shortLength-1]) + "…"
}

// relative is t as Discord's relative timestamp, which each member sees
// as, say, "in 3 hours".
func relative(t time.Time) string { return "<t:" + strconv.FormatInt(t.Unix(), 10) + ":R>" }

// pruneBatch names the batch that clears missed reminders.
const pruneBatch = "prune"

// prune starts the batch that clears reminders missed more than a week
// before the Firing. Its cursor is that cutoff, in Unix seconds, so a step
// that runs twice does no harm.
func prune(f *puffsy.Firing) error {
	return f.StartBatch(pruneBatch, strconv.FormatInt(f.At.Add(-keepMissed).Unix(), 10))
}

// pruneSize is how many reminders one step clears.
const pruneSize = 100

// pruneStep clears up to pruneSize reminders due before the cutoff, and
// carries on while there may be more.
func pruneStep(b *puffsy.Batch) (string, bool, error) {
	if b.Name != pruneBatch {
		return "", true, nil
	}
	cutoff, err := strconv.ParseInt(b.Cursor, 10, 64)
	if err != nil {
		return "", false, err
	}
	reminders := b.Collection("reminders")
	old, err := reminders.Query(puffsy.ByInt("due").LessThan(cutoff).Limit(pruneSize))
	if err != nil {
		return "", false, err
	}
	for _, doc := range old {
		if err := reminders.Delete(doc.ID); err != nil {
			return "", false, err
		}
	}
	return b.Cursor, len(old) < pruneSize, nil
}

func init() { puffsy.Register(Module) }

// main is never called: puffsy runs the Module through its exports.
func main() {}
