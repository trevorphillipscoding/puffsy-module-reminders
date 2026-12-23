package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trevorphillipscoding/puffsy-sdk/contract"
	"github.com/trevorphillipscoding/puffsy-sdk/puffsy"
	"github.com/trevorphillipscoding/puffsy-sdk/sdktest"
)

// admin is the Server Admin who opens the Pages.
const admin puffsy.ID = 7

// openReminders opens the Reminders Page with params and checks it drew.
func openReminders(t *testing.T, h *sdktest.Host, params map[string]string) []puffsy.Block {
	t.Helper()
	p := h.OpenPage("reminders", sdktest.AsViewer(admin), sdktest.WithParams(params))
	if p.Err != nil {
		t.Fatalf("opening Reminders with %v failed: %v", params, p.Err)
	}
	return p.Blocks
}

// tableOf is the one table among blocks.
func tableOf(t *testing.T, blocks []puffsy.Block) *puffsy.TableBlock {
	t.Helper()
	var found *puffsy.TableBlock
	for _, b := range blocks {
		if b.Table != nil {
			if found != nil {
				t.Fatalf("blocks %+v hold more than one table", blocks)
			}
			found = b.Table
		}
	}
	if found == nil {
		t.Fatalf("blocks %+v hold no table", blocks)
	}
	return found
}

// row is what a row of the Reminders table says, cell by cell.
type row struct {
	text    string
	id      string // the id parameter of the text's link
	due     time.Time
	member  puffsy.ID
	channel puffsy.ID
}

// rowsOf reads the Reminders table back.
func rowsOf(t *testing.T, table *puffsy.TableBlock) []row {
	t.Helper()
	var out []row
	for _, r := range table.Rows {
		var got row
		for i, c := range r.Cells {
			switch table.Columns[i] {
			case "Reminder":
				if c.Kind != puffsy.CellLink || c.Link.Page != "reminder" || len(c.Link.Params) != 1 || c.Link.Params[0].Key != "id" {
					t.Fatalf("the Reminder cell is %+v, want a link to the reminder", c)
				}
				got.text, got.id = c.Text, c.Link.Params[0].Value
			case "Due":
				got.due = c.Time
			case "Set by":
				got.member = c.ID
			case "Channel":
				got.channel = c.ID
			default:
				t.Fatalf("unexpected column %q", table.Columns[i])
			}
		}
		out = append(out, got)
	}
	return out
}

func TestRemindersListsTheServersUpcomingRemindersSoonestFirst(t *testing.T) {
	h := reminders(t)
	const kitchen puffsy.ID = 77
	h.AddChannel(kitchen)
	start := h.Now()
	set(t, h, ada, "3h", "later")
	set(t, h, bob, "1h", "bob's", sdktest.InChannel(kitchen))
	set(t, h, ada, "2h", "sooner")

	got := rowsOf(t, tableOf(t, openReminders(t, h, nil)))

	want := []row{
		{text: "bob's", due: start.Add(time.Hour), member: bob, channel: kitchen},
		{text: "sooner", due: start.Add(2 * time.Hour), member: ada, channel: sdktest.DefaultChannelID},
		{text: "later", due: start.Add(3 * time.Hour), member: ada, channel: sdktest.DefaultChannelID},
	}
	if len(got) != len(want) {
		t.Fatalf("the table has rows %+v, want %+v", got, want)
	}
	for i := range want {
		g := got[i]
		g.id = ""
		if !g.due.Equal(want[i].due) || g.text != want[i].text || g.member != want[i].member || g.channel != want[i].channel {
			t.Fatalf("row %d is %+v, want %+v", i, got[i], want[i])
		}
	}
}

// textOf is the text of every heading and paragraph among blocks, one per
// line.
func textOf(blocks []puffsy.Block) string {
	var s string
	for _, b := range blocks {
		if b.Text == nil {
			continue
		}
		for _, sp := range b.Text.Spans {
			s += sp.Text
		}
		s += "\n"
	}
	return s
}

func TestRemindersLeavesOutRemindersThatWereMissed(t *testing.T) {
	h := reminders(t)
	missed(t, h, ada, "1h", "missed")
	set(t, h, bob, "2h", "upcoming")
	h.TimePasses(time.Hour)

	got := rowsOf(t, tableOf(t, openReminders(t, h, nil)))

	if len(got) != 1 || got[0].text != "upcoming" {
		t.Fatalf("the table has rows %+v, want only the upcoming reminder", got)
	}
}

func TestRemindersSaysSoWhenNoneAreWaiting(t *testing.T) {
	h := reminders(t)

	blocks := openReminders(t, h, nil)

	if want := "No reminders are waiting. Members set them with /remind me.\n"; textOf(blocks) != want || len(blocks) != 1 {
		t.Fatalf("got %+v, want only %q", blocks, want)
	}
}

// linkNamed is the parameters of the link with this text among blocks'
// spans, and whether there is one. It must link to the Reminders Page.
func linkNamed(t *testing.T, blocks []puffsy.Block, text string) (map[string]string, bool) {
	t.Helper()
	for _, b := range blocks {
		if b.Text == nil {
			continue
		}
		for _, sp := range b.Text.Spans {
			if sp.Text != text || sp.Link == nil {
				continue
			}
			if sp.Link.Page != "reminders" {
				t.Fatalf("%q links to %+v, want the Reminders Page", text, sp.Link)
			}
			params := map[string]string{}
			for _, p := range sp.Link.Params {
				params[p.Key] = p.Value
			}
			return params, true
		}
	}
	return nil, false
}

func TestRemindersPagesThroughALongListWithoutGapsOrRepeats(t *testing.T) {
	h := reminders(t)
	var want []string
	// 30 reminders due at the same moment, so the first page ends among
	// them, then 15 more a minute apart.
	for m := range 30 {
		text := fmt.Sprintf("same %02d", m)
		set(t, h, puffsy.ID(100+m), "1h", text)
		want = append(want, text)
	}
	for n := range 15 {
		text := fmt.Sprintf("later %02d", n)
		set(t, h, puffsy.ID(200+n%3), fmt.Sprintf("%dm", 61+n), text)
		want = append(want, text)
	}

	var got []string
	var params map[string]string
	pages := 0
	for {
		blocks := openReminders(t, h, params)
		pages++
		for _, r := range rowsOf(t, tableOf(t, blocks)) {
			got = append(got, r.text)
		}
		next, ok := linkNamed(t, blocks, "Next page")
		if !ok {
			break
		}
		if pages > 5 {
			t.Fatalf("still paging after %d pages", pages)
		}
		params = next
	}

	if pages != 3 || len(got) != len(want) {
		t.Fatalf("paging gave %d pages of %q, want 3 pages holding %q", pages, got, want)
	}
	// The reminders due at the same moment come in no promised order, but
	// before the later ones.
	same := slices.Clone(got[:30])
	slices.Sort(same)
	if !slices.Equal(same, want[:30]) || !slices.Equal(got[30:], want[30:]) {
		t.Fatalf("paging gave %q, want each of %q once, soonest first", got, want)
	}
}

func TestRemindersLinksBackToTheFirstPage(t *testing.T) {
	h := reminders(t)
	for m := range 21 {
		set(t, h, puffsy.ID(100+m), "1h", "x")
	}

	first := openReminders(t, h, nil)
	if _, ok := linkNamed(t, first, "First page"); ok {
		t.Fatalf("the first page links to itself: %+v", first)
	}
	next, _ := linkNamed(t, first, "Next page")
	second := openReminders(t, h, next)

	if back, ok := linkNamed(t, second, "First page"); !ok || len(back) != 0 {
		t.Fatalf("the second page links back with %v, %v; want a link with no parameters", back, ok)
	}
	if _, ok := linkNamed(t, second, "Next page"); ok {
		t.Fatalf("the last page links onwards: %+v", second)
	}
}

func TestRemindersReadsABadCursorAsTheFirstPage(t *testing.T) {
	h := reminders(t)
	set(t, h, ada, "1h", "stretch")

	for _, from := range []string{"", "x", "12", "12.", ".r1", "-5.r1", "1.r1.r2", "99999999999999999999.r1"} {
		got := rowsOf(t, tableOf(t, openReminders(t, h, map[string]string{"from": from})))
		if len(got) != 1 || got[0].text != "stretch" {
			t.Fatalf("with from=%q the table has %+v, want the first page", from, got)
		}
	}
}

// openReminder opens the Reminder Page for id and checks it drew.
func openReminder(t *testing.T, h *sdktest.Host, id string) []puffsy.Block {
	t.Helper()
	p := h.OpenPage("reminder", sdktest.AsViewer(admin), sdktest.WithParams(map[string]string{"id": id}))
	if p.Err != nil {
		t.Fatalf("opening reminder %q failed: %v", id, p.Err)
	}
	return p.Blocks
}

// onlyReminder is the ID of the one reminder Reminders lists.
func onlyReminder(t *testing.T, h *sdktest.Host) string {
	t.Helper()
	rows := rowsOf(t, tableOf(t, openReminders(t, h, nil)))
	if len(rows) != 1 {
		t.Fatalf("Reminders lists %+v, want one reminder", rows)
	}
	return rows[0].id
}

// formOf is the one form among blocks, or nil.
func formOf(blocks []puffsy.Block) *contract.PageForm {
	for _, b := range blocks {
		if b.Form != nil {
			return b.Form
		}
	}
	return nil
}

func TestAReminderShowsWhoSetItWhereWhenAndItsWholeText(t *testing.T) {
	h := reminders(t)
	const kitchen puffsy.ID = 77
	h.AddChannel(kitchen)
	due := h.Now().Add(2 * time.Hour)
	text := "take the bread out\n" + strings.Repeat("and the cake ", 10)
	set(t, h, bob, "2h", text, sdktest.InChannel(kitchen))

	blocks := openReminder(t, h, onlyReminder(t, h))

	if !strings.Contains(textOf(blocks), strings.TrimSpace(text)) {
		t.Fatalf("the Page reads %q, want the whole text %q", textOf(blocks), text)
	}
	table := tableOf(t, blocks)
	if len(table.Rows) != 1 {
		t.Fatalf("the table has %d rows, want one", len(table.Rows))
	}
	cells := map[string]puffsy.Cell{}
	for i, c := range table.Rows[0].Cells {
		cells[table.Columns[i]] = c
	}
	if c := cells["Set by"]; c.Kind != puffsy.CellMember || c.ID != bob {
		t.Fatalf("Set by is %+v, want bob", c)
	}
	if c := cells["Channel"]; c.Kind != puffsy.CellChannel || c.ID != kitchen {
		t.Fatalf("Channel is %+v, want the kitchen", c)
	}
	if c := cells["Due"]; c.Kind != puffsy.CellTime || !c.Time.Equal(due) {
		t.Fatalf("Due is %+v, want %v", c, due)
	}
}

func TestAReminderOffersAFormToEditItAndAButtonToDeleteIt(t *testing.T) {
	h := reminders(t)
	due := h.Now().Add(2 * time.Hour)
	set(t, h, ada, "2h", "stretch")

	blocks := openReminder(t, h, onlyReminder(t, h))

	form := formOf(blocks)
	if form == nil || len(form.Fields) != 2 {
		t.Fatalf("got %+v, want a form with the text and the time", blocks)
	}
	text, when := form.Fields[0], form.Fields[1]
	if text.Name != "text" || text.Type != puffsy.StringSetting || !text.Required || text.Initial == nil || text.Initial.String != "stretch" {
		t.Fatalf("the first field is %+v, want the text, filled in", text)
	}
	if when.Name != "when" || when.Type != contract.SettingTypeTime || !when.Required || when.Initial == nil || !when.Initial.Time.Equal(due) {
		t.Fatalf("the second field is %+v, want the time, filled in", when)
	}
	var del *contract.PageButton
	for _, b := range blocks {
		if b.Button != nil && b.Button.Action == "delete" {
			del = b.Button
		}
	}
	if del == nil || !del.Destructive {
		t.Fatalf("got %+v, want a destructive delete button", blocks)
	}
}

func TestAMissingOrBadReminderAnswersAsMissing(t *testing.T) {
	h := reminders(t)
	set(t, h, ada, "1h", "stretch")
	id := onlyReminder(t, h)
	h.TimePasses(time.Hour)

	for _, id := range []string{id, "r999", "", "R1", "nope", "r1/../r2", strings.Repeat("r", 200)} {
		blocks := openReminder(t, h, id)
		if formOf(blocks) != nil || !strings.HasPrefix(textOf(blocks), "There's no such reminder.") {
			t.Fatalf("reminder %q drew %+v, want it missing", id, blocks)
		}
		if _, ok := linkNamed(t, blocks, "All reminders"); !ok {
			t.Fatalf("reminder %q drew %+v, want a link back to Reminders", id, blocks)
		}
	}
}

func TestAMissedReminderSaysSo(t *testing.T) {
	h := reminders(t)
	missed(t, h, ada, "1h", "stretch")
	set(t, h, ada, "2h", "later")
	id := rowsOf(t, tableOf(t, openReminders(t, h, nil)))[0].id
	if got := textOf(openReminder(t, h, id)); strings.Contains(got, "Missed.") {
		t.Fatalf("an upcoming reminder reads %q, want it not missed", got)
	}

	h.TimePasses(time.Hour)

	if got := textOf(openReminder(t, h, id)); !strings.HasPrefix(got, "Missed. It couldn't be posted when it was due.") {
		t.Fatalf("the missed reminder reads %q, want it to say it was missed", got)
	}
}
