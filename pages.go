package main

import (
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/trevorphillipscoding/puffsy-sdk/puffsy"
)

// pageSize is how many reminders a page of the Reminders Page lists.
const pageSize = 20

// showReminders draws the Reminders Page: the Server's upcoming reminders,
// soonest first, a page at a time. The from parameter is the cursor: the
// due time and ID of the reminder the previous page ended with.
func showReminders(v *puffsy.PageView) ([]puffsy.Block, error) {
	due, id, paged := readCursor(v.Params["from"])
	query := puffsy.ByInt("due").GreaterThan(v.Now().Unix())
	if paged {
		query = puffsy.ByInt("due").AtLeast(due)
	}
	// Reminders due at the cursor's moment were listed up to its ID. A
	// page reads up to puffsy's most results, so it'd skip some only if
	// more than that many came due at one moment.
	found, err := v.Collection("reminders").Query(query.Limit(puffsy.MaxQueryResults))
	if err != nil {
		return nil, err
	}
	var docs []*puffsy.Document
	for _, doc := range found {
		if at, _ := doc.Int("due"); paged && at == due && doc.ID <= id {
			continue
		}
		docs = append(docs, doc)
	}
	var links []puffsy.Span
	if paged {
		links = append(links, puffsy.Linked("First page", puffsy.ToPage("reminders", nil)))
	}
	if len(docs) > pageSize {
		docs = docs[:pageSize]
		last := docs[pageSize-1]
		at, _ := last.Int("due")
		from := strconv.FormatInt(at, 10) + "." + last.ID
		links = append(links, puffsy.Linked("Next page", puffsy.ToPage("reminders", map[string]string{"from": from})))
	}
	var blocks []puffsy.Block
	if len(docs) == 0 {
		blocks = append(blocks, puffsy.Paragraph(puffsy.Text("No reminders are waiting. Members set them with /remind me.")))
	} else {
		var rows []puffsy.TableRow
		for _, doc := range docs {
			member, _ := doc.Member("member")
			channel, _ := doc.Int("channel")
			text, _ := doc.String("text")
			at, _ := doc.Int("due")
			rows = append(rows, puffsy.Row(
				puffsy.LinkCell(shorten(text), puffsy.ToPage("reminder", map[string]string{"id": doc.ID})),
				puffsy.TimeCell(time.Unix(at, 0)),
				puffsy.MemberCell(member),
				puffsy.ChannelCell(puffsy.ID(channel)),
			))
		}
		blocks = append(blocks, puffsy.Table([]string{"Reminder", "Due", "Set by", "Channel"}, rows...))
	}
	for i, link := range links {
		if i > 0 {
			blocks[len(blocks)-1].Text.Spans = append(blocks[len(blocks)-1].Text.Spans, puffsy.Text(" · "), link)
			continue
		}
		blocks = append(blocks, puffsy.Paragraph(link))
	}
	return blocks, nil
}

// readCursor reads a from parameter, and says whether it is one. Anyone can
// edit a Page's parameters, so one that isn't a due time and a reminder's
// ID reads as none, the first page.
func readCursor(from string) (due int64, id string, ok bool) {
	at, id, found := strings.Cut(from, ".")
	due, err := strconv.ParseInt(at, 10, 64)
	if !found || err != nil || due < 0 || !isReminderID(id) {
		return 0, "", false
	}
	return due, id, true
}

// isReminderID reports whether id could be a reminder's ID: r and the
// reminder's number in base 36.
func isReminderID(id string) bool {
	n, ok := strings.CutPrefix(id, "r")
	if !ok || n == "" || len(n) > 13 {
		return false
	}
	return strings.Trim(n, "0123456789abcdefghijklmnopqrstuvwxyz") == ""
}

// allReminders links back to the Reminders Page.
var allReminders = puffsy.Paragraph(puffsy.Linked("All reminders", puffsy.ToPage("reminders", nil)))

// findReminder is the reminder with this ID, or nil if there's none. The ID
// comes from a Page's parameters, which anyone can edit, so one that can't
// be a reminder's is none too.
func findReminder(reminders *puffsy.Documents, id string) (*puffsy.Document, error) {
	if !isReminderID(id) {
		return nil, nil
	}
	doc, err := reminders.Get(id)
	if err != nil || doc.Revision == 0 {
		return nil, err
	}
	return doc, nil
}

// showReminder draws the Reminder Page: one reminder, by its id parameter,
// with a form to change its text and time, and a button to delete it.
func showReminder(v *puffsy.PageView) ([]puffsy.Block, error) {
	doc, err := findReminder(v.Collection("reminders"), v.Params["id"])
	if err != nil {
		return nil, err
	}
	if doc == nil {
		return []puffsy.Block{
			puffsy.Paragraph(puffsy.Text("There's no such reminder. It may have been posted or deleted.")),
			allReminders,
		}, nil
	}
	member, _ := doc.Member("member")
	channel, _ := doc.Int("channel")
	text, _ := doc.String("text")
	at, _ := doc.Int("due")
	due := time.Unix(at, 0).UTC()
	blocks := []puffsy.Block{puffsy.Table([]string{"Set by", "Channel", "Due"}, puffsy.Row(
		puffsy.MemberCell(member),
		puffsy.ChannelCell(puffsy.ID(channel)),
		puffsy.TimeCell(due),
	))}
	if !due.After(v.Now()) {
		blocks = append(blocks, puffsy.Paragraph(puffsy.Bold("Missed."), puffsy.Text(" It couldn't be posted when it was due. Give it a new time to post it then.")))
	}
	for line := range strings.Lines(text) {
		if line = strings.TrimSpace(line); line != "" {
			blocks = append(blocks, puffsy.Paragraph(puffsy.Text(line)))
		}
	}
	return append(blocks,
		puffsy.FormBlock(puffsy.Form{
			Action: "save",
			Title:  "Change it",
			Submit: "Save",
			Fields: []puffsy.Field{
				puffsy.TextField("text", "Text").Long().Required().Initial(text),
				puffsy.TimeField("when", "When").Required().Initial(due),
			},
		}),
		puffsy.DestructiveButton("Delete", "delete", "Delete this reminder? It won't be posted.", nil),
		allReminders,
	), nil
}

// changeReminder answers the Reminder Page's form, which saves the
// reminder, and its button, which deletes it.
func changeReminder(s *puffsy.PageSubmit) (puffsy.Submitted, error) {
	reminders := s.Collection("reminders")
	doc, err := findReminder(reminders, s.Params["id"])
	switch {
	case err != nil:
		return puffsy.Submitted{}, err
	case doc == nil: // posted or deleted since the Page was drawn
		return puffsy.DoneShowing("That reminder was already posted or deleted.", "reminders", nil), nil
	case s.Action == "save":
		return saveReminder(s, reminders, doc)
	case s.Action == "delete":
		if err := s.CancelTimer(timerPrefix + doc.ID); err != nil {
			return puffsy.Submitted{}, err
		}
		if err := reminders.Delete(doc.ID); err != nil {
			return puffsy.Submitted{}, err
		}
		return puffsy.DoneShowing("Reminder deleted.", "reminders", nil), nil
	}
	return puffsy.Submitted{}, errors.New("unknown action " + s.Action)
}

// saveReminder saves the reminder doc with the form's text and time, if
// they keep the rules a member's reminder keeps, and moves its Timer.
func saveReminder(s *puffsy.PageSubmit, reminders *puffsy.Documents, doc *puffsy.Document) (puffsy.Submitted, error) {
	text := strings.TrimSpace(s.Values.Text("text"))
	due, _ := s.Values.Time("when")
	var problems []puffsy.Problem
	switch n := utf8.RuneCountInString(text); {
	case n == 0:
		problems = append(problems, puffsy.FieldProblem("text", "A reminder needs some text."))
	case n > maxText:
		problems = append(problems, puffsy.FieldProblem("text", "A reminder can be at most 1000 characters. This is "+strconv.Itoa(n)+"."))
	}
	switch now := s.Now(); {
	case !due.After(now):
		problems = append(problems, puffsy.FieldProblem("when", "That time has passed. Pick one in the future."))
	case due.Sub(now) > maxAhead:
		problems = append(problems, puffsy.FieldProblem("when", "A reminder can be at most a year ahead."))
	}
	if len(problems) > 0 {
		return puffsy.Problems(problems...), nil
	}
	// The Timer first, as when a member sets a reminder. One that's
	// waiting keeps its Timer, moved; a missed one needs a new one.
	if err := s.SetTimer(timerPrefix+doc.ID, due, ""); err != nil {
		if puffsy.IsCode(err, puffsy.CodeTooManyTimers) {
			return puffsy.Problems(puffsy.FormProblem("This Server has too many reminders waiting. Try again once some have been posted.")), nil
		}
		return puffsy.Submitted{}, err
	}
	doc.SetString("text", text)
	doc.SetInt("due", due.Unix())
	if err := reminders.Put(doc); err != nil {
		return puffsy.Submitted{}, err
	}
	return puffsy.Done("Saved."), nil
}
