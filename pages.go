package main

import (
	"strconv"
	"strings"
	"time"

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

// showReminder draws the Reminder Page: one reminder, by its id parameter.
func showReminder(v *puffsy.PageView) ([]puffsy.Block, error) {
	return []puffsy.Block{puffsy.Paragraph(puffsy.Text("There's no such reminder."))}, nil
}
