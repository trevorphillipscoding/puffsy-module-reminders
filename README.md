# puffsy-module-reminders

A puffsy Module that reminds your members of things. A member runs `/remind me`, picks when from the suggestions or types their own, and writes what to be reminded of in a form. When the time comes, it posts in the same channel:

> ⏰ @ada, you asked me to remind you: take the bread out of the oven

`/remind list` shows a member their own reminders, only to them, with a button to cancel each. On puffsy's Dashboard, the Server's Server Admins see every reminder waiting, and can change or delete any of them.

## Install

A Server Admin runs:

```
/puffsy install github.com/trevorphillipscoding/puffsy-module-reminders
```

puffsy asks you to consent to one Capability:

- **Send messages**, so it can post the reminders. Each reminder posted counts toward its messages Budget, the default 60 an hour.

The consent prompt also shows its Schedule, every day at 03:00 server time, when it clears old missed reminders, and its two Pages, *Reminders* and *Reminder* (only by link).

reminders has no Settings.

## Commands

| Command | What it does |
|---|---|
| `/remind me when:<time>` | Opens a form for what to remind you of, then reminds you in this channel at that time. While you type the time, it suggests some: common times at first, and when you type a number, that many minutes, hours, days or weeks. |
| `/remind list` | Lists your reminders, soonest first, only to you, with a **Cancel** button for each. Cancelling updates the list in place. |

### Writing a time

A time is how far ahead, counted from when you send the form: `tomorrow`, or numbers each followed by a unit, with or without `in` in front. Units are minutes (`m`, `min`, `minutes`), hours (`h`, `hr`, `hours`), days (`d`, `days`) and weeks (`w`, `wk`, `weeks`). So `in 3 hours`, `90 min`, `1h30m`, `2 days 4 hours` and `1w` all work. Reminders go up to a year ahead.

## Pages

On puffsy's Dashboard, reminders adds two Pages to your Server, for its Server Admins only: find them on the Server's Pages tab, or on reminders' Install page.

- **Reminders** lists the reminders waiting in the Server, soonest first, 20 at a time: what each says (cut short), when it's due, who set it, and the channel it'll be posted in. **Next page** and **First page** move through a longer list. Missed reminders aren't listed.
- **Reminder** opens from a reminder in that list, and shows it in full. Its form changes the reminder's text or time: the time is in the Server Timezone, and must be in the future and at most a year ahead, and the text at most 1000 characters, as when a member sets one. **Delete** deletes it, after asking. A reminder that was posted or deleted meanwhile shows as missing.

Changing a reminder keeps whose it is and where it's posted; the member sees the change in `/remind list`, and it's posted at its new time. Giving a missed reminder a new time posts it then. Server Admins can read every member's reminders this way, so members should know their reminders aren't private from them.

## How reminders work

- **Your own.** In Discord, each member sees and cancels only their own reminders; Server Admins see and change everyone's on the Dashboard (see [Pages](#pages)). A member may have 25 at once.
- **Where.** A reminder is posted in the channel or thread where its form was sent, mentioning the member it's for. The mention pings them; nothing in the text can ping @everyone, @here or a role.
- **When.** puffsy posts it within about a minute of its time. Reminders survive puffsy restarting, and one that came due while puffsy was down is posted once it's back.
- **A busy puffsy.** If puffsy is too busy to post a reminder, or the Module has used its messages Budget for the hour, it tries again every 5 minutes for up to a day.
- **Missed reminders.** A reminder that couldn't be posted (its channel was deleted, say, or the Module was paused or suspended when it came due) is listed in `/remind list` as missed, with when it was due, so the member knows. The daily clear-up removes missed reminders a week after their time.
- **Limits.** Each Server can have 1000 reminders waiting at once (puffsy's limit for a Module's Timers). Past that, setting another is refused until some have been posted.
- **Uninstalling.** Uninstalling cancels every reminder that's waiting. If you install reminders again within 30 days, the reminders that were waiting show in members' lists as missed.

## Develop

You need Go 1.26 and TinyGo 0.45.

```sh
go test ./...   # the tests drive the Module through sdktest, the SDK's fake puffsy
make release    # test, build module.wasm with TinyGo, and check its manifest
```

Pushing a `v*` tag runs the release workflow, which does the same, attests the build and publishes a GitHub Release with `module.wasm` attached.

| File | Purpose |
|---|---|
| `reminders.go` | The manifest, the Command, the form, the Timers that post reminders, the cancel buttons and the daily clear-up. |
| `pages.go` | The Reminders and Reminder Pages, and saving and deleting from them. |
| `times.go` | Reading the times members type, and the suggestions while they type. |
| `reminders_test.go`, `pages_test.go` | Tests through `sdktest`. |
| `Makefile` | `make release` runs the same steps as the release workflow. |
| `.github/workflows/release.yml` | Builds, attests and publishes a Release when you push a tag. |

### For Authors: what this Module shows

reminders is an ordinary Module, with no powers other Modules lack. It's a worked example of:

- **Forms opened by a Command.** `/remind me` checks the time and opens the form straight away, before any slow work, since puffsy defers a Command at about 2.5 seconds and a form can't be opened after that. The form's custom ID carries how far ahead the reminder is.
- **Autocomplete** on the `when` option.
- **Timers**, one per reminder, keyed by its ID, so cancelling one is `CancelTimer`. Times are worked out from `Now()`, puffsy's clock, never `time.Now()`. A Timer that comes due more than once (puffsy delivers at least once) finds the reminder already gone and posts nothing.
- **Ephemeral replies with buttons**, answered by editing the message they sit on.
- **A batch** started from a daily Schedule, which clears old records a page at a time, with the cutoff as its cursor so a step that runs twice does no harm.
- **Pages.** *Reminders* is a table paged with a cursor in its parameters: the due time and ID of the last row, so reminders due at the same moment are neither skipped nor repeated. Each row links to *Reminder*, an unlisted Page that takes the reminder's ID as a parameter. Parameters are untrusted, so a bad ID shows as missing, as does one that's gone.
- **Forms and destructive buttons on a Page.** *Reminder*'s form starts with the reminder's values, answers problems beside each field, and on save moves the reminder's Timer by setting the same key again. Delete is a destructive button, which puffsy confirms before submitting.
