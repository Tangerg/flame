# Component Lab

The Lab is the manual inspection entry for Flame's production components and
recorded product scenarios. It is separate from the product router. The
Foundation and Business catalogs own story IDs, variants and source links.

## Run

From the repository root after `make setup`:

```sh
npm run lab --workspace @flame/web
```

Vite opens `http://127.0.0.1:4174/lab/`. Select a story by search or use a
captured link:

- `/lab/?panel=foundation&level=advanced`
  Switch between All, Basic and Advanced with the arrow keys. Search for
  `MessageActions`. Open its own example, then the matching Conversation
  variant. Rate the reply and keep a draft while the comment dialog opens.
- `/lab/?panel=foundation&story=pane-split&variant=records&mode=inspect`
  Open a note from the history and write in the adjacent editor. Drag the
  separator or use the arrow keys. Hide the editor and restore it. Check
  the selected note and draft, then go back to the row with Escape.
- `/lab/?panel=foundation&story=record-panel&variant=history&mode=inspect`
  Return to the row with Escape. Remove a record and continue at its
  neighbor. Compare the dates with `story=event-history&variant=seconds`.
- `/lab/?panel=foundation&story=suggestion-popup&variant=retry&mode=inspect`
  Tab to the retry action and return to the editor after activating it.
- `/lab/?panel=foundation&story=transfer-progress&variant=running&mode=inspect`
  Stop and resume with the keyboard. Compare the staged upload and the
  last byte. The stop action disappears when the transfer finishes.
- `/lab/?panel=foundation&story=input&variant=styles&mode=inspect`
- `/lab/?panel=foundation&story=async-content&variant=stale&mode=inspect`
  Check a file and retry using the keyboard. The check survives and focus
  returns to the list. Compare `variant=text-retry` and `variant=text-loading`.
- `/lab/?panel=foundation&story=decision-bar&variant=plain&mode=inspect`
  Open the sharing options with Enter, choose a duration and go back. Focus
  follows the review and then the menu trigger. Compare `variant=pending`
  with the two pending states of `story=split-button`.
- `/lab/?panel=foundation&story=message-actions&variant=latest&mode=inspect`
  Tab from the sent message to the reply. Rate it and move away, then compare
  with `variant=earlier`. On touch the commands stay visible. Try editing in
  `story=sent-message&variant=editable` at the narrowest width.
- `/lab/?panel=foundation&story=selection-popover&variant=scrolling&mode=inspect`
  Select across lines in either direction and scroll the source out of view.
  Try Escape, Shift+F10 and opening the excerpt. Closing the reader returns
  focus to the text. A restored selection should stay quiet.
- `/lab/?panel=foundation&story=table-reader&variant=wide&mode=inspect&font-size=18&locale=zh-CN&theme=dark`
  Follow the dates across the table. At the far end, check that the first
  visible hour keeps both digits. Expand the table and check the same date,
  hour and last column. Press Escape and scroll back. Widen the preview
  until all 13 hours fit, then narrow it slowly. The date column should
  stay still and the scrollbar should disappear once. Compare
  `variant=compact` and `variant=scrolling`. Only overflowing tables need
  a scroll stop in the tab order.
- `/lab/?panel=foundation&story=menu-actions&variant=nested&mode=inspect`
  Open the same actions with Enter and Shift+F10. Navigate into the submenu
  and back, then discard the draft and cancel. Focus returns to the opener.
  The disabled variant omits the empty submenu.
- `/lab/?panel=foundation&story=select&variant=styles&mode=inspect`
  Open the first list, press Escape, then immediately Tab and open the other.
  The second list must keep focus as the first fades. Repeat with Enter to
  choose an option. In `variant=searched`, filter for a time zone and try
  both keys again. Click outside and check that focus can follow the click.
- `/lab/?panel=business&story=business-agent-scenarios&variant=waiting&mode=inspect`
- `/lab/fixture.html?fixture=agent&state=waiting&approval-arrival&sidebar=open`
  Choose **Deliver approval in 3 seconds**. Scroll into the long answer or
  several turns back. The request must rise from the composer and leave the
  passage in place. Escape or Enter in the first half second must do nothing.
  Edit the command. The caret should be at its end. Escape brings the
  proposal back. Change it again and use Tab and Enter on **Allow once**.
  The line should show the command as you wrote it, and focus should move to
  the composer as the request folds away. Repeat with a draft, with
  the Dock open, with reduced motion, and with a long multiline command.
- `/lab/fixture.html?fixture=agent&state=history-paged&sidebar=open`
  Scroll up with the wheel, then with Page Up and Home. Earlier turns should
  be there before their place is reached. The line at the eyes must not move
  while they come in.
- `/lab/fixture.html?fixture=agent&state=plan-review&sidebar=open`
  Leave a draft in the composer. Request changes, enter a note and select
  a word backwards. Fold with Escape and reopen with Enter. Typing should
  replace only that word. Switch to approval, fold and reopen. The selected
  option should have focus. Repeat by clicking the heading in `question-multi`
  with a checked answer and a note. The composer draft should survive submission.
- `/lab/fixture.html?fixture=agent&state=waiting-patch&sidebar=open`
  Tab into a long patch. Scroll to the last line with End. Select All and
  copy just the patch, including its last newline. Copy part of a line. Edit
  a line, including file headers and change markers. Escape should bring the
  proposal back.
  In `waiting-edit`, the text that goes should stay above the field while the
  new one is edited. Compare one line with six, then two with sixty-four.
  Check that short replacements fit and long ones scroll independently.
  Try deleting the replacement and check its empty label.
- `/lab/fixture.html?fixture=agent&state=file-review&sidebar=open`
  Open the first file below the reply. Step through the three edits and
  back. Only the second was revised at approval. The third adds a line
  break. With the Dock open, Tab to the renamed file and check both paths.
  Escape closes the paths and keeps focus on the row. Reveal the last two
  files with Enter. Focus should land on the fifth file. Tab to the last
  file and fold the list again. Focus should stay on the toggle. Try the
  far end of that row with the pointer. Its arrow should turn in the file
  icon column. Open **Worked for 1s** and the edit in it to check the
  original proposal. Failed
  and declined changes must stay out of the file list.
- `/lab/fixture.html?fixture=agent&state=stopped-before-reply&sidebar=open`
  Check that **Regenerate response** appears beside **Stopped**. Compare
  with `canceled`, where the reply already has a regenerate action, and
  `provider-error`, which offers **Retry**. In the app, stop before the
  first word, type a draft, and regenerate. The draft should stay put.
- `/lab/fixture.html?fixture=agent&state=diagram-reading&sidebar=open`
  Watch both diagrams load with full and reduced motion. The reply should
  settle without bouncing or flashing a scrollbar. Open the Dock at
  1440 × 900 and check the final node and participant. Widen the Dock
  until the diagrams scroll, then use the arrow keys to read the other
  end. Enlarge a diagram and press Escape to return to its button.
- `/lab/fixture.html?fixture=agent&state=unknown-outcome&sidebar=open`
  Type a draft, then open each action from the tray. Check that focus follows
  the link and that Details reveals the reason and any arguments. Right-click
  the user message. Copy and fork should be available. Press Enter on
  **I’ve checked**. Focus should return to the intact draft. Check that edit,
  restore and regenerate are available again and both tools still show an
  unknown result. Repeat with `&motion=off` and the Dock open.
- `/lab/fixture.html?fixture=workspace&state=dock-review`
  Select some draft text. Switch to the last tab through the overflow menu,
  scroll it out of sight and choose it again. Check the selection and the
  full active label. Drag a background tab across the strip and cancel at
  the edge. Try the context menu from the draft, then with Shift+F10 on
  the tab. After Escape, typing and arrow keys should resume where they left
  off. Reorder with the keyboard grip. Widen the Dock until the menu disappears,
  then narrow it just enough to bring the menu back. Press Delete on the
  rightmost tab and check that the remaining tabs fit without the menu.
  In Chinese, keep only Changes and open Subagents beside it. In the macOS
  app, check the same pair with room to spare. Leave the add menu open, then
  dismiss it. The plus must stay beside the last tab throughout, with no
  switcher flickering in and out.
- `/lab/fixture.html?fixture=shell&state=populated&motion=full` to fold Pinned
  above Folders and Recent. The heading should stay put. The gap below it
  should close in step with the list. Open it with Enter, then reverse a
  fold midway and check that the other headings return to the same places.
  Fold all three groups. The headings should line up one navigation row
  apart. Click just inside the top and bottom edges to toggle each group.
  Check that no scrollbar appears beside the headings or in the empty list.
- `/lab/fixture.html?fixture=shell&overlay=finder&finder=pages` to search
  for `freight`. Go to the second page and open zone 21. Its session
  disappears. The search returns to the same query and page with zone 22
  selected. Use `&finder=unread` to fail the first read or `&finder=outdated`
  to fail the next read. With `&fork=labels`, compare worktree codes in
  the session picker and in Search workbench.
- `/lab/fixture.html?fixture=shell&overlay=import` to compare the current title
  with the archive. Check the earlier import to keep the current title, or
  replace the session to load the archived one. Use `&state=empty` for a new
  import. Without the overlay, rename a session with `&rename=changed`,
  `&rename=unread` or `&rename=checking` to inspect a conflicting title, a
  failed refresh or a lost reply. Resize across 760px while editing or
  checking the result. The draft and focus should stay in the dialog. Close
  to return to the same row, or the sidebar toggle if the drawer is closed.
- `/lab/fixture.html?fixture=shell&fork=moved` to start a parallel session.
  Pick a worktree by its session title or folder and confirm. The recorded path changes before
  confirmation, so select a destination again. Try `fork=empty` for no
  available worktrees, `fork=unread` for a failed preview or `fork=expired`
  for a rejected confirmation. Choose a new worktree to inspect the full
  patch, including a rename and a binary file. Open the menu for “Trace
  replay recovery” to copy a conversation in a folder without a Git repository.
- `/lab/fixture.html?fixture=shell&fork=labels` to compare sessions with the
  same title. Two worktrees share the first seven characters of their IDs.
  Check their names in recent sessions, folder groups and the destination
  picker. A local folder that looks like a worktree ID keeps its name.
- `/lab/fixture.html?fixture=agent&state=idle&fork=lost` to lose the response
  after creating a copy. Open the original session and resume from the notice
  above the composer. The copy should open with the same conversation.
- `/lab/fixture.html?fixture=agent&state=feedback` to rate a reply. Keep a
  comment and deselect the rating in the editor. Add `&feedback=unread` for
  a failed initial read or `&feedback=lost` to lose the first save response.
  Close the editor and reopen it from the reply. Check the original result
  three times to see a failed lookup, a pending save and the saved comment.
  With `&feedback=conflict`, change the comment and choose a negative rating.
  Compare both fields, keep one from each version and continue editing.
  Repeat with `&feedback=first` to start with two empty editors. The other
  window saves first and the same choices should appear. Choose a positive
  rating and enter `Please link the change log.` on a fresh load to match
  the other window. The editor should close without asking you to compare.
  With `&feedback=similar`, replace “staging” with “deployment”. The two
  comments should highlight “deployment” and “production”. Check that both
  lines survive the choice. On a fresh load change only the rating and
  submit with Command-Enter or Control-Enter. The merged preview should
  focus Cancel. Tab to Continue editing to review both changes before saving.
  With `&feedback=interrupted`, change just the comment, refresh after the
  failed read, keep the local text and save again. The second change needs
  a fresh choice. With `&feedback=changed`, the source itself has changed
  and the draft stays readable without offering to overwrite the reply.
  With `&feedback=history`, the latest reply should already have a negative
  rating. Focus the earlier reply's actions or point at them to see its
  positive rating and open its saved comment. With `&feedback=offline`,
  open the warning on the action row to read the comment again.
- In `fixture=workspace&state=settings`, press Cmd+F or Ctrl+F and search for
  **Interface size**. Open the size menu and try Find. The menu should keep
  focus. Press Escape then Find without waiting for the list to fade.
  The entire query should be selected. Repeat using Enter to choose. Escape
  should clear the query and keep focus in search. Hold the key to check
  that it does not close settings too. Release and press Escape again.
  The conversation and open Dock should return together. Repeat with a
  search that has no matches and an input method composing text.
- In a desktop conversation, type a draft and select two words backwards.
  Open Settings with Cmd+, or Ctrl+, and focus its search. Return with Escape.
  Type a digit immediately, without clicking. It must replace just those
  words. Confirm Undo restores them. Repeat in native WebKit with a caret
  between two words. Opening Settings from a button returns to that button.
- `/lab/fixture.html?fixture=workspace&state=settings&pane=brand` to open the
  middle picture. Move through the set with Left and Right. Resize before
  and after zooming, save the current PNG and close back to the middle tile.
  In `fixture=agent&state=long-content`, only the images in the same reply
  should appear together. With focus on the image, arrows pan it instead.
- Use `fixture=workspace&state=settings&pane=notifications` to check the
  current permission and preview the chime. Enabling system notifications
  can request browser permission. Open a second tab on the same origin,
  change Completion sound there and check the first tab without reloading.
  Previewing the sound must leave both switches unchanged.
- `/lab/fixture.html?fixture=workspace&state=dock-work-inbox` for a pending
  question, three failed or interrupted runs and project reviews. The copied
  report retains the original failure in its history only. Open a run and
  return with Escape.
  Follow a review into the project and back. Use `&target=run-export` for a direct
  link. Escape should return focus to the failed run. Use `&research=unread`
  for partial results and `&inbox=empty` for a clear inbox.
  With `&inbox=projects`, compare the question and the runs with the same
  session title. Open each run and check its project, then use Escape to
  return to that row. Try `&agent-state=waiting-edit` or `&agent-state=plan-review`
  to see the file awaiting approval or the first step of a proposed plan.
  With `&research=gaps`, choose page 10 of Annual report 2025 from its menu.
  Fill in the text and return to the inbox. The report should keep focus
  and the project count should fall by one.
  With `&research=duplicates`, open either copy of Order summary. Its short
  ID should match in the inbox, the reader and the list of materials.
  With `&inbox=interrupted`, open the oldest run. Its title gains “for July”
  during a refresh. A second refresh loses a page and the pending requests.
  Go back and retry. The new title and question should remain visible throughout.
  With `&background=partial`, the first project’s background status is unavailable
  once. The second project should show that work is paused before you retry.
- `/lab/fixture.html?fixture=computer&state=receipt` to run a sample expression
  twice with the shortcut. Edit it before checking the result. The first lookup
  fails, the second is pending, and the third should show one original run.
  End control and try to start again to see a refusal. With `state=answer`,
  decline the request and look up the answer. Neither scenario runs code
  or connects to a desktop.
- `/lab/fixture.html?fixture=workspace&state=dock-terminal` for terminal tabs.
  In a narrow Dock, add tabs until **All terminals** appears. Select the
  first tab from the menu and rename it. Split the view and close a tab.
  The other pane should stay open. Widen the Dock with
  the menu open, then press Escape to return to the selected tab.
  Use `state=dock-browser&target=http://localhost:4174` to open the address
  from the terminal. Try an invalid address, then a local one. Lab cannot
  start a shell or browser. Close the connection error and check that the
  address is ready to edit.
- `/lab/fixture.html?fixture=workspace&state=project-home` to edit project
  instructions, rename, archive and restore the project. Use
  `&agent-state=question` to follow a pending question into the session and
  `&target=project-agent` for a project without sessions. Changes stay in Lab.
- `/lab/fixture.html?fixture=workspace&state=dock-schedules` to start a monthly
  schedule. Enter 32 as the day and try to create it. Narrow the window until
  the panel closes. Widen it again and correct the entry without losing the
  instructions. Changing the repeat setting to daily removes the day field.
- `/lab/fixture.html?fixture=workspace&state=dock-trajectory&trajectory=interrupted`
  to filter the first page to Session-only calls, then to its last Run.
  Request newer records, retry the interrupted read and check the Run's
  time on the next page. Go back and turn the page again. Tab away during
  the read to check that focus stays with the control you chose.
- `/lab/fixture.html?fixture=workspace&state=project-research` for research
  drafts. Start a conclusion and return to the list. Open the conclusion about
  support priorities. Its evidence has moved one line. Accept it again and
  check that the unfinished conclusion still has its text and citations.
  Discard that draft. Revise the conclusion about outages and cite its
  changed passage again. After you accept it, going back once should show
  the list.
  With `&research=pages`, open Annual report 2025 on page 3 and go to
  page 4. The first read of page 4 fails. Check that page 3 cannot be
  edited from there, that the original opens on page 4 and that you can
  still turn the page. Retry to correct page 4.
  With `&research=gaps`, choose a page inside a range from the list of
  materials. Open another missing page from the reader, then press Escape
  to return to the list.
  With `&research=conflict`, move the service agreement to a different
  Project. A refusal keeps the chosen destination visible and blocks another
  submission. Close the dialog and check focus on More. With `&research=lost`,
  the same move succeeds. Check its result without sending a second move.
  After a reload, revise a conclusion instead, accept it and open its
  evidence. Check the result there, or back on the form. Neither way should
  lead to an empty form.
  With `&research=correction`, enter text on page 3 of Annual report 2025.
  Save, compare the two versions, choose one and continue editing before
  saving. Use `&research=page-retry` to interrupt the comparison read,
  `&research=other-page` for an independent correction and
  `&research=new-pdf` for a replacement preview that locks the editor.
- On `state=dock-agent-memory-recorded&memory=checking`, approve the
  second pending memory. The result check stays above the list when the
  item moves. Check three times to see a failed lookup, a pending result
  and a confirmed review. Tab through the list while the check is visible.
  With `&memory=lost`, save a new memory and close the read-only editor
  before checking the result.
- On `state=dock-schedules&schedules=superseded`, disable the first
  schedule. Another edit changes its time to 07:45 UTC before the first
  answer is checked. Checking must keep the changed time.
- With `&schedules=conflict` or `&memory=conflict`, delete an item.
  Try stopping the rule on `state=dock-file-watch&file-watch=conflict`.
  Another edit must prevent a second confirmation and return focus to
  **Cancel**. Close the dialog and check the new record before trying again.
  With `&schedules=removed` or `&memory=removed`, save an edit. The item
  disappears while your draft stays available to read. Saving again is disabled.
- On `state=settings`, add `&pane=providers&providers=lost` or
  `&pane=mcp-servers&mcp=lost`. Change a switch or try **Test connection**
  or **Reconnect** in a row menu. Check the result to return to the same
  switch or menu button. With `&providers=changed` the connection changes
  before the probe runs. With `&providers=superseded` it changes after the
  probe runs and the reply is lost. Check the original result, then test
  again to see the status of the current connection.
  With either lost reply, remove a connection or delete a server, close
  the dialog and filter out the row. The result check should remain
  under the search field and name the affected provider or server.
- On `state=settings&pane=providers&providers=none`, search for
  **Embedding model**. Connect Azure OpenAI and use **Custom…** to save a
  deployment name. Search for the name, reopen the dialog and press Escape.
  Focus should return to **Custom…**. Try saving a different name with
  `&providers=changed` to check a conflict and `&providers=lost` to recover
  the saved name without resubmitting.
- On `state=settings&pane=tools&tools=checking`, expand **linear** and
  turn off **Update issue**. Keep the switch in view as the result check
  appears. Check three times for a failed lookup, work in progress and
  the final result. Filter out the tool before checking to return focus
  to search. Resize the window with the table open and tab between switches.
- On `state=settings&pane=hooks&hooks=superseded`, change repository
  trust. One file then disappears. Check the result and verify that the
  new rules stay untrusted. With `&hooks=removed`, all repository files
  disappear. You can still check the action. With `&hooks=checking`, move
  focus away during the third check and verify that it stays there.
- `/lab/fixture.html?fixture=workspace&state=dock-worktrees&worktrees=lost`
  drops the first response to creating, staging or releasing a worktree,
  or starting its first session.
  Before checking the first session, return to the list and inspect a
  different worktree. The original page still offers to check the result.
  Use `&worktrees=changed` to change the version of the unused tree during
  release. Only a new confirmation can release the updated version.
  With `&worktrees=sessions`, retry the unread session. Compare the two
  matching titles, then open the session on worktree `c41f09b8`. It
  disappears before the host can open it. Start a session on `5be2910`
  to see a session created in another window.
  With `&worktrees=picker`, compare the latest title with the older pinned
  session. Use the arrow beside Open session. Search for `invoice` to see
  two matching titles. The first read of page two fails. Try again to
  find the freight notes. Choosing Reconcile returns loses that session
  and restores the search.
- `/lab/fixture.html?fixture=workspace&state=dock-acp&acp=lost` to lose the
  answer to the first message. Type the next one before checking the result.
  It should stay in the field and appear as a draft in the list. Try the same
  flow in a new Session and check that its draft stays with the new Session.
  Leave the Session before checking and reopen it. A confirmed message
  should leave the field unless you edited it. With `&acp=checking`, the
  first check fails, the second reports work in progress, and the third
  confirms the message. Leave the Session during the third check. Its
  draft marker should clear without moving focus. With `&acp=expired`,
  the result has expired and the message stays in the field.
  With `&acp=agents`, start a first message for Pi in another folder. Change
  the folder in **Open an existing session** and reload. Resuming the draft
  should still show Pi and its original folder. Reload with `&acp=agents-unread`
  to retry the agent list or without `acp` to choose a replacement for Pi.
  In **Open an existing session**, turn to Pi's second page. Edit the folder
  and check that the rows and page controls disappear. Submit the folder
  again to start from its first page, or submit `/Users/visual/projects/billing-service`
  to see the invoices. Press Escape as a Session opens and stay on the
  list when it arrives. With `&acp=unlisted`, enter `ses_7f20` in the
  default folder. Switching from OpenCode to Pi clears the ID. Enter it
  again to open the warehouse receipts instead of the orders query.
- `/lab/fixture.html?fixture=workspace&state=project-reviews` for PR reviews.
  Open #412. In **Overview**, try recording a finding on line 0 or 1.5. Move to the
  summary and submit. The line should keep its text and take focus. Escape
  there undoes the invalid entry without closing the dialog.
  Start a finding from a line in **Changes**. Return to the
  list or reload the page. Open the draft in **Overview** to return to that
  line. With a draft still open, load `&reviews=moved` and check that the
  earlier version keeps it. Use `&reviews=conflict` or `&reviews=lost` on
  a new load to check refusal or recovery of the first command. Check the
  outcome after leaving the review and again with a draft edited before
  recovery. In **Discussion**, write a comment and switch pull requests.
  Reopen the draft and try `&reviews=unconfirmed` to keep the warning with it.
  With `&reviews=conflict`, review the new commits and move the draft to the
  new commit before publishing. Changes in this scenario stay in Lab.
- `/lab/fixture.html?fixture=workspace&state=dock-documents` for documents and
  their editors. Open the annual report, change previews, type a page number and
  return with Escape. The presentation includes a chart and an earlier revision.
  Select the chart, edit its data and try an invalid number. Check that the field
  takes focus and that canceling leaves the table unchanged. Change one dimension
  and leave another blank. Saving should return to that field. While editing
  chart data or writing a new document, narrow the window until the panel
  closes. Widen it and check that the dialog and its values return.
  Use `&documents=empty` for an empty list or `&documents=unread` for a retry.
  With `&documents=linked`, start on page 4 of the earlier preview. Press
  Escape and wait for focus to return to the report as the list loads. Try
  again and Tab into search immediately. Focus should stay in search.
  With a test clipboard, copy the research reference, switch previews
  and copy it again. Only the render ID should change. Confirmation should
  stay on the button, leaving the page visible.
  Reply to the annual report’s comment, resolve it and reopen it from **All**.
  With `&documents=reviews`, open **Page overview**. Only pages 1, 2, 5
  and 6 have a human review. Select page 1 for another review and verify
  both marks. Move with the arrow keys and Home or End. Escape should
  return to the trigger without turning the page. Choose pages 3 and 4
  with Enter and add them to the draft, then jump to the next open page (7).
  Open a past review and check that each preview keeps its own draft.
  With `&documents=page-failed`, retry page 2 after the first download fails.
  Page 3 has a damaged image. Only pages that load can be added to a review.
  With `&documents=setup`, try to preview the report and recalculate the workbook.
  Check the required programs for each action and expand the technical details
  to see the original error. Leave the report while the preview is pending.
  A late failure should name the report and clear on the next navigation.
  The report can still be cited without a preview.
  With `&documents=checks`, open the report. Jump to page 3 from the text
  recognition results and page 10 from the error. The original results keep
  a separate entry for each page. Open the workbook and follow the errors
  to Revenue C3 and Forecast B63. Check the cell and its formula together
  at the largest font size. Preview setup should ask only for LibreOffice.
  Open the address beside the sheet names. Enter `XFE1` and check the
  field error. Press Escape to keep the selection. Go to
  `'North America''s forecast'!$AA$120` and check that 31.8 is visible.
  Select `Revenue!A2:C4` and add the selection to a message. Move to
  Forecast, then open the reference in the composer. All nine cells
  should be selected again on Revenue. Move to another cell and press
  the same reference a second time. It should restore the range again.
  Hover over the reference. The values should come first, including the
  error and its formula in C3. On North America's forecast compare
  `A1:B100`, `A1:B101` and `A1:AA120`. Their references list up to
  200 cells and say when one or two more are left out. Focus the reference
  and press Down Arrow. Tab into the preview and press End. The last row
  and **Reference details** should both be visible. Open the details and
  check the request and revision. Escape returns to the reference.
  Repeat with a paragraph in the hosting offer and the chart on slide 1
  of the outage briefing. Enter should return to that paragraph or chart
  even if you have selected something else.
  With `&documents=slides`, open the outage briefing at a narrow width.
  Its first slide should fit above the slide actions. Search for
  `Response` to compare two slide numbers. Choose slide 10 and open
  **Whole slide**. Search for `Event 6` to select **Queues drained** or
  `Call tree` for the group without a position. Press Shift+Tab from
  the element selector to move a positioned element with the arrows.
  Try Escape during a drag and during a resize. Releasing the pointer
  should leave the original position and dimensions intact.
  Escape in a changed text field should restore its value. Escape again
  should select the slide. Check the hidden slide at 11 and the untitled
  slide at 13. Advance to the end and go back without losing focus.
  With `&documents=exports`, the hosting offer has two previews from the same
  second. Choose the earlier one (`666666667`) and check its ID in the PDF
  and ZIP export options. Retry the interrupted ZIP and cancel it halfway
  through. Export the Forecast sheet of the workbook as CSV. These transfers
  stay inside the fixture and do not write files.
  With `&documents=suggestions`, deselect the second paragraph in the hosting
  offers, close and reopen the document, then add the selection to the draft.
  Undo and add it again from the history. Check the spreadsheet formula,
  compare the chart data and open the original version of the older suggestion.
  With `&documents=drafts`, open the original version of the hosting offer,
  add all four edits to the draft and compare versions. One paragraph has
  changed on both sides and another has been removed. Close and reopen the
  document before updating the draft. Check that the choices survived and
  that the two remaining paragraphs are accounted for.
  With `&documents=versions`, open **Dispatch notes** and compare the two
  consecutive paragraph changes. Page through **Revision history**, compare
  against the import, then go back a page. Open the edit ending in `1212121`
  before comparing against it. Its text loads slowly. Check that its timestamp
  and text appear together, then verify its short ID in the restore dialog.
  With `&documents=lost`, open **Operation details** after the first comment,
  review or suggestion decision loses its response. Recover it and check
  that a newer draft survives. With `&documents=conflict`, another reply
  arrives when you resolve a thread, or another reviewer dismisses the
  suggestion first. Your document should stay unchanged. Comments, reviews
  and suggestions stay in Lab. Other writes, including saving a revision,
  are refused.
- `/lab/fixture.html?fixture=agent&state=form-replies` shows a form reply and a
  follow-up from a tool. Open the original from the summary, search for
  `9007199254740993` and `Source block`, and check the previews in the turn rail.
  In English, find `the`. Open the Dock, advance to the third match and close
  the Dock. The selected sentence should stay in view. Press Escape in Find
  and check that typing resumes in the draft.
- `/lab/fixture.html?fixture=agent&state=genui-report` for mixed Markdown and installed assistant blocks. Add `&stream-arrival` to stream a second answer or `&without=genui` to inspect the same source with the renderer disabled.
- `/lab/a2ui.html?scenario=coverage&stream&lines` for scoped search.
  Type East before the rows arrive. The two matching stations report 0
  and 11 kWh. The hidden zone named East must not add South. Inspect the
  original indices after sorting and copy the visible columns. South alone
  has no observation. Reset to three observations from four stations.
- In `coverage` enter a search with an IME while streaming. Keep the
  candidate active while appending rows and finishing. Confirm that
  results follow committed input, including cancellation and clearing.
- In `reference` change the speed to 4 for 12 m at 3 s. Preview other
  points by keyboard, pointer and tap. The reference stays at 3 s.
  Sort the inline time column. Ten follows nine. Avoid a second disclosure.
  Check `invalid-reference` and `invalid-width` for an ambiguous authoring
  request and a row with a missing cell. Never present a partial sum.
- `/lab/a2ui.html?scenario=stream` for incremental rendering in the reading list.
  Select **Show interface** and **Next chunk** until Seats arrives. Change
  seats before the estimate appears. Check the new count, toggle annual
  billing and try the local buttons. Reset and structural list actions wait for
  **Close block**. Only **Finish** enables submission. Values must survive
  completion, scrolling and reflow. **Replay** starts a fresh source.
- In `stream-edits&stream` set Seats to 0, clear Note and turn off Annual
  billing before the final defaults. Leave the reading viewport and
  return. Type a note and keep focus through the late check, the draft
  replacement that omits Note and closure. The total stays zero and the
  switch stays off. Clear and retype the note after finishing the reply.
  Check that Reset keeps its height when the error beneath Review appears
  and clears. Reset restores 5 seats, the note “Final” and annual billing.
  Repeat with an empty seat count and with a composed note. Stop before
  closure and inspect unsent edits. Try `stream-invalid`
  and `stream-conflict` with streaming and a changed count. No active
  controls survive a rejected graph or an incompatible field type.
  Open `stream-conflict` directly. The invalid default must be rejected
  even without an edit.
- Add `&lines` to a streaming fixture to advance one source line at a
  time. Observe `[data-genui-state]` and `data-genui-closed` for the actual
  client lifecycle. The motion preference can change independently.
- In `stream-rows&stream&lines`, focus the second checkbox as soon as
  it appears. Step to the name and count fields at a width that fits
  the row. The checkbox should stay in place and keep keyboard focus.
  Change North to East, tick it and set
  Cases to 0. West initially has no Cases editor. Move up and Reset stay
  disabled until closure. Close and check West has 3, East has 0 and its
  check mark, and total cases is 3. Reset restores West and Updated with
  3 and 4. Repeat with a cleared count, a missing name and after reflow.
  In `stream-unkeyed` no position-only editor can be used before closure.
- Repeat with `stream-duplicate` and `stream-removed` after editing North.
  Its last confirmed value must stay read-only. Check the unsent fields
  include the north ID. In `stream-invalid-tail` check the unfinished text
  is confined to the source disclosure. Stop on an earlier line and return
  after unmounting. No input, playback or submission may resume.
- In `stream-flow&stream&lines` choose Transit before descriptions arrive.
  Stage reads 2. Arrival of Dispatch must leave Transit selected. Check
  only the matching detail appears. Use arrows, pause, close and replay.
- In `stream-readings&stream&lines`, check the control and price above the
  pending diagram and chart. Change Quantity to 0 before Radius arrives.
  The unavailable radius must leave the total at 0. Restore 2 and check
  the circle and USD 18 recover. Check narrow and wide widths and motion off.
- In `scopes&stream&lines`, type in Notes while Summary is still pending.
  When Summary arrives and again at close, Notes must remain selected with
  the same note and focus. Switch to Summary and back using the keyboard.
  In `validation&stream` open the dialog and edit its note before closing
  the block. In `stream`, toggle Checklist, then collapse and reopen
  Before purchasing while the rest of the view arrives.
- In `registration&stream&lines`, change Workshop seats to 3 and check
  that Materials shows 24 credits. Keep typing as the form closes.
  Inspect the accessibility tree at Contact name. Its required error
  should be described once, then disappear as the name becomes valid.
  Tab past the note while it is hidden. Enable it and enter a note.
  Review the resolved name, count and note. Cancel and change the name
  before opening the review again. Start over restores two seats, clears
  errors from unfinished input and hides the note. It sends nothing.
  Check `invalid-button-group`, `invalid-drawing`, `invalid-followup`,
  `invalid-context` and `invalid-reset` show source without a live action.
- In `message-only`, review an empty message, whitespace and a message
  larger than 16 KiB. Each should show a localized reason without opening
  a confirmation or submitting anything. A short message opens a review
  with just the text. Cancel it and verify the field keeps its value.
- In `decimal&stream` close the block, copy the live sentence and verify
  that three uses cost exactly 0.3 credits. Both the change and remainder
  are zero. Compare two and four. Clear the input, reset and finish.
  The grouped sum is 0.3 and 1.005 rounds to 1.01.
- Open `journey` at wide and narrow widths. Focus the last step as soon
  as it appears. Check that a wide row or narrow column stays in place.
  Use the arrow keys, click the last step, then play, pause and reset.
  The explanation, radio choice and copied sentence must agree.
  Resize with keyboard focus on a step and review at 320 px with large text.
- In `trail` change the vertical radius and sweep direction. Check the starting
  point at 0°, bottom at 90°, top at −90° and closed trails at ±360°.
  The arrow is tangent to the outer trail. Check `invalid-flow` and
  `invalid-radius` for rejection. In `invalid-preview&stream` choose
  **Next chunk**, then **Stop reply**. Source appears only after stop.
- In `fares`, start at 8 trips and check 24 against 18. Six ties, zero
  favors single rides. Copy all three amounts together with units. Clear
  the input and check for missing values. Review at 320 px with large text.
- In `gears&stream&motion=full` close the block. Count 12 teeth on the left
  and 8 on the right, offset by 22.5°. Play. At 180° the output
  is −270°. Pause, step back, edit, resume and repeat after a remount.
  **Disable motion** must pause the sweep. Playing again advances by slow
  steps. Check system reduced motion independently. In `binary` the arrow
  visits 7, 11 and 9 with a matching explanation in both directions.
  The underline appears only on the final match. In `geometry` reduce
  the radius below 20 to hide the dimension, then restore it.
- In `sweep`, try −360, −90, 0, 90 and 360. Check direction, a genuinely
  empty sector at zero, synchronized percentage and signed caption.
  In `stations` select each scaled target by keyboard and pointer, then
  clear the selection. The connecting curves never intercept clicks.
- In `expansion` reduce the sample count to 5 to restore the drawing.
  Check `invalid-instances`, `invalid-repeat`, `invalid-group`,
  `invalid-shape`, `invalid-rotation` and `invalid-format`. A rejected
  block has no active model controls. Compare copying a repair request
  with copying the original. Neither sends a message.
- Open `invalid-shadow`, then `invalid-shadow&stream` with **Next chunk**
  and **Finish**. Both must reject the shared name `lowest` and keep the
  source. Never show a final price of `lowest USD`. The copied request
  should explain unique names without revealing `lowest`. In `invalid-syntax`
  check the location and path guidance without copying the example string.
  In `invalid-catalog` check that the repair request mentions the root
  call, argument order and the Skill without including the unknown widget.
- In `signed&stream`, start changing the range before the drawing arrives.
  Keep the same value through closure. Drag across
  zero or use the exact field, arrows and slow playback. The seven stops
  from −0.3 to 0.3 should agree, with no accumulated rounding. The vertical
  marker reads 20 at the top and −20 at the bottom. Check focus at each
  edge. A gesture in a different block leaves playback alone.
- In `inspection`, open the plot data and sort the table. Use the menu
  to inspect sources or copy Markdown. In Records select the unnamed site.
  Check that the button is named by row number and a missing name stays
  missing on copy. Filter to East. A copied table
  keeps the displayed order, escaped text and zero. It excludes West,
  internal fields and indices. Select one row and copy just that row.
  Switch tabs, visit the start of the list and return. Verify that the
  tab, filter, selection, order and plot disclosure survive. Use arrows
  to preview another point without changing the selection.
- `invalid-track` and `invalid-button` retain the source with no active
  controls. `invalid-rows` reports malformed data without dropping a row.
- In `shares&stream`, edit both inputs before closure. The inputs
  keep their DOM identity at closure. Clear one
  field and check that the total and both shares become unavailable.
  The comparison between costs must disappear and return when the input
  is restored. Set both costs to zero before finishing. Expect a zero total,
  equal costs, a negative delta against 1,000 and two explicit zero-total
  notices. Finish the answer, restore just one amount and check 100% and
  0%. Try an invalid count, Escape, then reset. Repeat at 320 px, in dark
  mode and in Chinese.
- In `allocation`, distinguish progress (6 of 15) from capacity (6 of 12)
  and the unavailable prior order. Set the order to zero. The fraction
  should lose its unit and the progress should never animate. Try packing
  more than 12 and check the range notice. In `routes`, choose B, filter to
  A, then clear the filter. The route description follows the visible row.
  In `invalid-slider`, inspect the rejected range and the original source.
- Use `scenario=local` for billing, visibility, relative edits and reset,
  `forms` for filters, choices and calendar checks, and `validation` for a
  submit button gated by multiple fields. With no scenario, an invalid
  threshold must leave **Send review** usable. In `validation` it must
  disable submission until corrected or reset. In `scopes`, check a hidden
  tab's required note and edit each row independently.
- In `pickup`, type just a minus sign in the empty weight field or clear
  the cutoff and fill only its hour. Review stays disabled until the edit
  is complete, cleared with Escape or reset. In WebKit, enter a weight,
  Shift+Tab to the cutoff minutes and press Backspace, then Escape.
  The cutoff should clear, the weight should stay and Review should work.
  Repeat with the required pickup time and check that Review stays disabled.
  In `pickup&stream`, start the same edit before the buttons arrive. Close
  the block and finish the reply. Focus and the incomplete segment should
  survive both updates. Escape clears only the active edit and keeps focus.
  Reset during a partial edit should restore all three defaults.
  Check error messages with a different browser and app locale. Try the
  first and last allowed times, then a pickup with seconds. Submit and
  check the captured local time and decimal string.
- In `choices`, filter City by `montreal`, tab to Montréal and press Space.
  Search for `bike cargo` under Transport. Select the result and submit.
  Check that the captured payload includes both the train and the bike.
  Try `&locale=de&font-size=17` on a narrow screen. The standalone A2UI
  page accepts the same eight locale tags as the workspace fixture.
- Add `&receipt=lost` to `choices` or `scopes`. Confirm the reviewed
  message and data, then press Tab to
  check the result. The first check leaves the same action to try again.
  Edit a field, then check again. The captured submission must still show
  the original values. In `scopes`, submit South and check that only that
  row offers the check. Toggle activity and show the interface again
  before the second check to exercise recovery after a remount.
  With `&receipt=reconnect`, focus the check and let the background answer
  arrive. Focus should move to the result. Enter must leave it there
  without sending the form again.
- In `numbers`, add one and check that submission captures a string.
  Empty input and division by zero must show a dash. Zero and the empty
  count remain visible. Check the larger of two adjacent exact integers.
- In `data` check two matching months and a total of 18,380 at 7,500.
  Select March, sort the table, and inspect the source indices in the bars.
  At 9,000 only May qualifies. The detail and submit action should become
  unavailable until March is visible again or May is selected. Clear the
  hidden selection. Check an empty search result, a gap in April on the
  full trend, and exact decimals in `sources`.
- In `plans` start at 12 hours. B saves 504 USD and A costs 210 more.
  Choose A and inspect the expanded table. At zero hours the order reverses.
  The source index still identifies A and the comparison follows the selection.
  Reset to B and verify the same results after reflow. Try `&stream` and a
  narrow viewport with enlarged text. In `teams` inspect the grouped
  rows. Blue covers 12 hours from indices 0 and 2, Red covers 6 from index 1.
  Change the day count and submit one team. Only the selected team name
  and updated hours should be sent.
- In `samples`, check both endpoints at 18 and a zero at the center. Increase
  the scale to 3 and check the peak, delta and table at 27, +18 and 27.
  The selected sample starts at zero. Change x to -2 in the table and to
  3 on the slider. Check that x, y, selection and focus stay synchronized.
  Choosing the same point twice must keep the slider numeric.
  In `calendar` the initial date plus two days gives March 1, 2028. Try zero
  days and clearing the date. Unavailable inputs must not turn into zeros.
- In `plot` the first two January releases must be closer than the next
  pair. Select Jan 12 and check that P95 has a gap and reads “Not measured”
  in the details. Select Jan 22 and check that P95 returns to 162. Move the
  threshold and select a release with the mouse and arrow keys plus Enter.
  Confirm that the trend and details reflect the selected release. Check
  the exact values and original indices in the expanded data. Inspect
  overlapping hours, negative estimates and uneven numeric positions in
  `intervals`. In `precision`, the line must show both subnormal values. The
  bars have the same estimated height but only B meets the exact threshold.
  Check `invalid-axis` retains the raw values without a graph.
- In `geometry` drag the radius on the circle from 30 to 60. The area
  ratio becomes 4. Check exact entry, keyboard and reset. Start playback,
  interrupt by editing, switch tabs and scroll the block out of view.
  Remount paused. In `bearings` move the horizontal point, then advance
  the angle in ten-degree steps. In `orbit` drag vertically and play to
  360 degrees. Verify one point at zero, a closed trace at the end and stopped playback. Check reduced
  motion, touch scrolling and narrow layouts. In `samples` scrub across
  the curve and release. Inspect the selected sample in the table.
  `invalid-row-binding`, `invalid-result` and `invalid-handle` must display
  no working controls. Inspect the diagnostic in the original source.
- In `diagram` drag the radius. Check the circle, arc, diameter and area.
  The two metrics should sit side by side on wide screens and wrap as
  whole values on narrow screens.
  Select the API and Storage nodes by mouse and keyboard. In
  `invalid-diagram` a selection outside the draft must be rejected.
  In `comparison` switch among Chinese prose, both revisions and the code
  patch. Verify the exact text copied in each mode.
- In `images` switch between a landscape and portrait image, open the small
  tool capture, zoom, then close it. Mislabeled, missing, later and external images
  remain unavailable. Add `&stream` to any scenario to review early
  local edits, closure, completion and replay. Images
  should only load on completion. After **Close block**, choose **Stop reply**.
  Confirm that images show an unavailable notice. In a form the fields should
  remain editable, their existing values intact and submission disabled.
- In `budget` edit monthly costs and durations, add an item and compare
  each share with the weighted total. Set all costs to zero and check for
  missing percentages. Check the top two monthly costs. Try moving a row during an
  unfinished number edit. Enter 40 months, try removing the item, return to
  the field and press Escape. Both errors clear and focus stays in the field.
  After deletion, Tab should enter the remaining list or reach Add item.
  In `tasks` edit two labels to match, tick one,
  reorder, remove it, add another, filter the summaries and reset.
  Keep the edited record and focus distinct across changes in both themes.
  The `invalid`, `invalid-list`, `invalid-keys`, `invalid-action`, `invalid-template`,
  `invalid-secret`, `invalid-date`, `invalid-syntax`, `invalid-catalog`,
  `invalid-limit` and `interrupted` scenarios keep the original source under
  a closed disclosure. Expand and copy it. Inspect the failure category.
  In `invalid-sampling` and `invalid-calculation` an unbounded range or a
  field collision should leave the data unavailable, never a plausible result.
- In `genui-report&stream-arrival`, edit the first note before starting a
  second reply. Reset and submit one report. The other report must retain
  its own draft and receive no feedback from the first.
  While a reply is still streaming, focus a control in the open block.
  Continue typing or using the arrow keys after the reply completes.
  Verify focus and the edited value survive without a second click.
- `/lab/fixture.html?fixture=agent&state=prose-blocks&sidebar=open&motion=full`
  contains two copies of `accepted result` in one reply. Select a word
  backwards with Shift+Left in the draft and immediately drag over the
  second copy in the reply. The quote action should appear when you
  release the pointer. Quote it and type to replace the entire word,
  including the last character selected. Add the first copy
  with Ctrl+Shift+Q. Open each chip and check which copy is selected.
  No actions should appear on return. Drag again, press Escape and copy.
  Repeat with the context menu and the Dock open.
  With `&without=selection-quote`, copying should still work and the
  quote action should disappear from both places.
- `/lab/fixture.html?fixture=agent&state=wide-tables&font-size=18`
  shows three bus services and the stop records. Open the Dock. Find
  `到站时间` in the first message. The field should sit beside the Session
  title, clear of the highlight. Step through `站` and back with the buttons.
  Drag the split in both directions. The header should stay on one line.
  Close Find and check the title menu. Focus the first table and
  press Right twice and Left once. Move one stop each time. Drag to stop 16
  and toggle the Dock. Drag the divider until the conversation reaches its
  minimum width, then back slowly. The service name should stay pinned and
  the first visible time should keep every digit. Find `午班` without losing
  the stop. Find `07:09:00` and check that
  the whole time clears the service name. Quote `20:47:00`, scroll back to
  stop 1 and follow the quote. Open the preview with Enter after focusing
  the expand button. The service names should stay beside
  the times as you scroll sideways. Check the header, alternating rows and
  hover across that boundary. Escape should return to the same control and
  column. Hover and drag the horizontal thumb. All three rows should keep
  their height, with the times clear of the thumb. Open the second table
  and Tab to a file. The link must stay clear
  of the first column. Repeat at 14 px and check that a table that fits has
  no pinned column or horizontal scrollbar.
- In a new conversation, ask for a table with one column for each year from
  2020 through 2032 and one row of figures. Follow up with a short code
  example. Adjust the Dock so the conversation just overflows vertically.
  From the end, scroll to 2032 and find `2022`. Let the jump finish.
  Nudge the divider. The highlighted year should stay at the same height
  even if the return button appeared during the jump. Close the Dock so
  both replies fit. Reopen it and check the height again. With the
  table about 624 px wide, scroll horizontally to the last column.
  The highlighted year should sit beside the pinned label. Quickly
  narrow the table to about 496 px. Check that the label never covers
  the year, including on the next close and reopen. Scroll the
  conversation a few lines while keeping the year in view, resize and
  check that it stays at the new height.
- In a conversation, ask for a wide table with an Arabic header and times
  including seconds. The row label should stay on the right as Left advances
  to the next column. Check the thumb, Find, the expanded table and a table
  with explicit center and end alignment. Try a second table with uneven
  columns. A short horizontal scroll should stay where it stops.
- `/lab/fixture.html?fixture=agent&state=numeric-tables&sidebar=open&font-size=14`
  shows hourly counts for four weeks, a forecast and timed observations.
  At 1440 × 900 check that all 13 hours from 06:00 to 18:00 fit before
  opening the Dock. The striped rows should span the same width as the
  toolbar. Scroll down inside the first table, then open the Dock and drag
  the divider. Keep the same day in view, with the date heading above the
  dates and all digits clear of the thumb. Repeat from the bottom of
  the table. The last day should remain fully visible as the horizontal
  thumb appears. Check the first and last columns in both directions.
  If more days arrive, keep reading the same day through the next resize.
  In the desktop app, focus the table and press Right three times. The
  first hour should be 09:00. Continue to the end. Check that 18:00
  and its counts are fully visible when the thumb reaches the edge.
  Press Left to step back one hour. Check again at the narrowest split.
  Repeat at 18 px with the table scrolled down. Find `12:00`, resize,
  then close the Dock. Both edges should show whole hours. At 14 px
  find `2027` and narrow the conversation by one column. Keep the match
  visible. Scroll away by hand, resize and press Enter in Find to return.
  Scroll to the last year before searching for `2022`. Drag the divider
  to the narrowest split. Keep the highlighted year clear of the pinned
  label. Repeat at 18 px. Check the seconds in the last table.
  Add `&stream-arrival` and start the four-day reply. Keep the thinking
  cue until the first heading is readable. Check that the date and hours
  stay in place as each count arrives, with no horizontal scrollbar at
  14 px. Repeat with the Dock open and at 18 px. This time, the thumb
  should keep its length and the first date should sit below its heading.
  In a conversation, try the same hours with empty cells, negative decimals
  and missing values marked with a dash. Check that a longer note still
  has room to wrap. In WebKit, repeat a sentence in each row, also in
  bold. The finished rows should stay put. Copy the table and check both
  the Markdown and the rich text. Put a heading immediately above the
  table. Only the heading should appear while the separator arrives.
- `/lab/fixture.html?fixture=agent&state=table-reading&sidebar=open&font-size=18`
  shows 80 observations. Both tables should fill the reading column.
  At 1440 × 900 drag the Dock divider to the narrowest conversation.
  Keep `Checks` on one line. Select the number at the end of a row, then
  drag the vertical thumb beside it. Each gesture should have one target.
  In a table just tall enough to scroll when a sentence wraps, slowly
  widen the conversation until all rows fit. Approach the same width
  from the other side. Check that the last row, the toolbar and the
  block below the table settle in the same places.
  Add `&stream-arrival` to compare a model's HTML table with its source.
  Check that complete rows appear as a grid while the fenced example stays
  code. Quote the second Pine Grove stop and check the evening row on return.
  Hover the two-row summary. The headers should stay in place and clear
  of the actions. Open the summary with Enter. Its preview should keep
  the reading width. Align the first header with the title, with a short
  keyboard cue beside it. Tab to the file link. The cue should disappear
  and the link should have focus. Reopen by mouse and check for no cue.
  Open `README.md` in `fixture=workspace&state=dock-files`
  and compare the table width with the code above it.
  Align row 18 just below the header and narrow the
  window until the owner names wrap. Row 18 should still lead the visible
  range. Open the full table at that row and press Escape to return to the
  same control. Quote `Observation 6` and scroll it just behind the pinned
  header, still inside the table viewport. Activate the chip. The full row
  should reappear directly below the header.
  Quote the full owner in row 5. Open the Dock. The chip should still
  identify the fourth occurrence after the name is shortened. Activate
  it with Enter. Check the selection in row 5 and the keyboard cue beside
  the reply. It should clear the table and stay visible as you scroll.
  Tab to the table actions. Repeat with `observation06` in
  `state=code-reading` and with a short prompt in `state=long-conversation`.
  The prompt cue belongs beside the bubble. In the same conversation,
  find `observation43`, close Find, quote it and jump to the end. Use
  Enter on the chip, then Tab. Check that the line stays visible and
  focus reaches the code actions without jumping to the earlier table.
  Find `Observation 58` in the table at the default text size. Toggle the
  Dock by pointer. The search field should keep focus and the highlighted
  row should remain visible, including the wrapped owner. Repeat with
  keyboard focus on the Dock toggle. Scroll away, toggle again and
  check that Find leaves the reading position alone.
- `/lab/fixture.html?fixture=agent&state=pasted-text&motion=full&sidebar=open`
  shows two timing reports, one sent and one in the draft. From the bottom,
  hover the two-column table. Elapsed and Trials should keep their number
  alignment on opposite sides of the column. Clear the pointer, then
  expand the sent report without scrolling first. Its first visible lines
  should stay in place. Collapse it with the keyboard and find `Trial 26`.
  Try entering the whole phrase at once in a narrow window with motion off.
  The first match should appear clear of the search bar without pressing Enter.
  Quote `Trial 11` and collapse the report. Open the chip and check that
  the report expands to show the selection.
  Select a few words backwards in the draft and click the attachment.
  Check the first line, edit the last one and save. Type immediately to
  replace the selection. Undo that change and move the report into the message. Undo
  and redo both block changes. Open the chip by keyboard and press Escape
  then Enter to reopen it. Repeat while editing the sent message and check
  that the main draft stays intact.
- `/lab/fixture.html?fixture=agent&state=long-content&stream-arrival&motion=full&stream-reveal=smooth&sidebar=open`

Use the Agent or Workspace sidebar to switch scenarios. In the inspector,
both themes follow the same selection. Standalone links keep the current
appearance and drop inputs specific to the previous snapshot. Open a link
in a new tab to keep the current scenario in view.

In the last fixture, check that the newest prompt stays in view as the
earlier reply loads its images. Open the generated SVG and press Escape.
Focus should return to the drawing. Jump back to the newest prompt.
Choose **Stream a reply in 3 seconds** to review uneven
delivery of mixed-language prose, a table and code. Set `stream-reveal=typewriter`
to compare the two reading modes, or `motion=off` to check reduced motion.
Repeat with `state=long-conversation` to check the same stream beyond the
reader's first window. Start at the end, scroll up several screens during
delivery, then return while the reply is still growing. The reader should
land on the latest text without replaying the intervening paragraphs.
Only new arrivals fade in. The last line should stay above the composer.

Open `state=long-conversation` with a cold cache. Slow down the Markdown
renderer request. Type a draft before the replies appear. The first
readable lines should stay in place. In the app, open Find while loading
and check that the pending query finds its first match when ready.

Block the renderer request once. Check that the original text is
selectable and searchable and that there is only one warning. Select
part of the draft, unblock the request and click Retry. Type to replace
just the selection. Repeat with `state=table-reading` and check that
the table returns. If the retry also fails, dismiss the warning and
keep reading. In `state=waiting-patch`, start editing the proposal
while the renderer loads and check that focus stays in the editor.

Select the last two characters of a draft from right to left. Press
Shift+Tab to reach Retry, then Enter. Typing after the notice closes
should replace those two characters. Repeat with a failed retry and
press Space on Close. The same selection should return. Try again and
open Find before the retry completes. Keep focus and the query in Find.

At 1440 × 900 the turn rail in `state=long-conversation` overflows.
Scroll over the marks to see earlier turns. The edges should fade where
more turns are available, with no visible scrollbar. Drag across the marks,
reverse direction and release outside the rail. Check that the preview
closes and the last turn reached stays in view.

Find `Question 4` and step from 41 to 42 with Enter. Both should land
at the same height, with or without motion.

Find `Trial 22`, `Observation 58` and `observation43` in turn 40. For
each search, open and close the Dock, then press Escape. The long prompt
should stay expanded and the table or code should keep the line in view
as the reader releases the rest of the history. Repeat after scrolling
away inside the table. Closing Find should leave the new position intact.
Press Escape and immediately reopen Find several times. Leave the field
empty on alternate attempts. Repeat with the first record under the
pinned header and wait for the long prompt above to settle between
attempts. The row should stay at the same height before you type, even
after six cycles. The draft selection should return when you finish.
Repeat with motion off in the native app.
Find `Observation 58` again. Check that the header and records on both
sides of 58 are visible. Drag the divider back and forth across the width
where the owner wraps. Toggle the Dock several times. The hit should stay
at the same height. Press Enter on the single centered result. The row
should stay still. Scroll a few rows within the table, keeping 58 visible,
and repeat. The table and the hit should return together. Try the header,
row 1, row 80 and the first and last lines of the code.

Quote `observation43` in the code. The word and number in separate cells
above it should not count as another copy. Jump to the bottom, open the
Dock and follow the chip back. Only the code identifier should be selected.

Select part of a draft. Click an earlier turn in the margin, then jump to
the bottom. Typing should replace just the selection. Leave the pointer
over a mark, Tab to the rail and use Home, Page Down and End. The preview
should follow keyboard focus until the pointer moves. After End, scroll
the rail up and press End again. The last preview should return. Only
Enter or Space should move the conversation. Move the pointer away and
Tab out without jumping. The current mark should return to view.
Reload with `stream-arrival`. Once the reply starts, click a turn several
screens back that hasn't been shown yet. It should stay at the reading
line as the reply grows. Jump to the bottom to resume following.

In `state=canceled`, type a draft and choose **Add to draft** under the
unused message. Its text should precede the draft, with focus in the editor
and nothing sent. Undo should restore the original draft.

The Lab compiles shared UI and local StyleX from source. Rebuild icons after
editing them. After editing an installed component,
regenerate its published ESM through the [plugin build](../../../plugins/README.md#shared-page-resources).
If Vite keeps an old linked icons bundle, start the Lab with
`npm run lab --workspace @flame/web -- --force`.

```sh
npm run lab:build --workspace @flame/web
```

The static preview writes `out/web/lab`. For native qualification, open a
loopback HTTP Lab URL in a disposable Wails host with isolated app identity and
data. Keep its ordinary zoom and bindings. Validate packaged startup separately
using the production entry and staged assets. See
[native review](#native-review).

## Use

Use the UI library to browse Foundation examples. Basic and Advanced filter
the same catalog. All also includes the two complete layouts. Scenarios
opens the separate Business catalog. Exact component names come first in
search results. When a variant matches the remaining words, open the result
to try that variant.

Copy a story link to retain its catalog, level, scenario, viewport, theme,
locale, font size, motion, and view mode. Search text stays local. Compare
themes in separate preview documents.
Change the viewport to test reflow while preserving the active draft. The
canvas fits both boards when their dimensions or the available space change.
It restores a saved zoom and position for matching dimensions. Change
appearance or select **Reload example** to reload the preview.

Use the background with drag, touch pan and pinch, or Ctrl/Command-wheel. The
focused background supports arrows, `+`, `-`, and `Home`. Fit and 100% stay
outside the transformed preview. Use the observation panel to inspect actual
activations, sample callbacks, and render failures. It keeps bounded in-memory
evidence and reports text length or redacts credential-shaped values.

## Extend

Put reusable `@flame/ui` components in Foundation, including full interactions
such as reading a long selection or browsing pictures. Examples should work
with local values alone. Business examples show how product features use them.

In `foundationCatalog.ts`, spread `basic` for a single control, visual element
or layout primitive. Spread `advanced` for a complete task such as choosing
a file, reviewing changes or following a conversation. Show a combination
as a variant of its main component. Name the other component in the variant
title to make the combination searchable.

Add a typed story to the appropriate catalog and a colocated lazy example
accepting `LabExampleProps`. Specify source path, natural viewport, and
nonempty variants. Report meaningful public interactions through `observe`.
Use the production component and shared providers directly. Add product
scenarios through `FixtureStory` with the existing fixture vocabulary.

### Fixture contracts

Recorded product fixtures compose real feature owners over an in-memory
Runtime transport. Author the snapshot before the transport captures it.
Unmodelled operations fail explicitly. Load installed component ESM and
metadata from their published packages. Keep snapshots inert unless the
interaction itself is under inspection.

The fixtures own input selection and the business clock. They reuse product
folds, public protocol snapshots, Theme, locale, and accessibility behavior.
Keep live provider calls, actual desktops, and user data out of preview
fixtures. An observed visual action demonstrates client behavior. Validate
product authority and durable recovery through the real Runtime suite.

## Verify

Exercise the same scenario, theme, locale, and viewport through entry, action,
and return. Check focus, selection, draft, and scroll continuity. The inspector
shows import or render failures alongside event evidence. Use the
[design specification](../DESIGN.md) for visual decisions.

```sh
npm run lab:build --workspace @flame/web
npm test --workspace @flame/web -- --project runtime
```

Use the Lab for manual qualification and the Runtime project for real service
integration. The normal Web check builds the production bundle independently.

## Native review

Repeat the affected Lab task in [Wails](../../desktop/README.md). Inspect the
same material through entry, action and return. Check selection, draft, focus
and scroll position across resize and text zoom. Compare [boundary roles](../DESIGN.md#boundary-roles)
in both themes and with reduced motion. For startup, storage, installation or
delivery changes, repeat the task against an isolated Runtime with the rebuilt
release. Stop its workers and remove the disposable profile and app afterward.

## Design comparisons

| Inspect                                            | Lab example                                                            | Production owner                                                                                                                                               |
| -------------------------------------------------- | ---------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Enter an exact path, address or identifier         | Foundation `literal-field`                                             | [Connection](../src/features/connection/settings/ui/ConnectionPane.tsx), [Worktree](../../../plugins/task-worktrees/component/dialogs.tsx)                     |
| Enter code and check the current draft             | Foundation `code-field`                                                | [Manual code](../../../plugins/computer/component/manual.tsx), [Command arguments](../src/features/chat/message/ui/cards/ApprovalArgsEditor.tsx)               |
| Replace or remove a saved value                    | Foundation `saved-value-field`                                         | [Plugin settings](../src/features/plugins/ui/PluginSettingsDialog.tsx), [MCP](../../../plugins/mcp/component/connectionFields.tsx)                             |
| Check and mask a draft key                         | Foundation `secret-field`                                              | [Providers](../../../plugins/providers/component/connectionDialog.tsx), [MCP](../../../plugins/mcp/component/connectionFields.tsx)                             |
| Copy a color in two formats                        | Foundation `color-sample`                                              | [Brand assets](../../../plugins/brand/component/component.tsx)                                                                                                 |
| Choose a theme by its colors                       | Foundation `theme-choice`                                              | [Theme settings](../src/features/theme/public/preferences/ThemeSection.tsx)                                                                                    |
| Choose a preset or enter an exact color            | Foundation `color-palette`, `color-field`                              | [Accent](../src/features/theme/public/preferences/AccentSection.tsx), [Theme colors](../../../plugins/custom-theme-editor/component/component.tsx)             |
| Edit a name or note with a length limit            | Foundation `limited-text-field`                                        | [Watch rules](../../../plugins/filewatch/component/editor.tsx), [Terminal](../../../plugins/workspace-console/component/terminal.tsx)                          |
| Enter or choose a working folder                   | Foundation `folder-field`                                              | [Schedules](../../../plugins/schedules/component/dialogs.tsx), [ACP](../../../plugins/acp/component/originFields.tsx)                                          |
| Separate selection from commands                   | Foundation `select` and `dropdown`                                     | [Usage periods](../../../plugins/usage/component/component.tsx), [plugin actions](../src/features/plugins/ui/PluginRow.tsx)                                    |
| Offer the same actions by button or right-click    | Foundation `menu-actions`                                              | [Session menu](../src/features/navigation/public/SessionActionsMenu.tsx)                                                                                       |
| Read or change a shortcut                          | Foundation `shortcut-keys`, `shortcut-list`                            | [Shortcut settings](../src/features/command/shortcuts/ShortcutsPane.tsx), [Command menu](../src/features/command/menu/ui/CommandMenu.tsx)                      |
| Choose with hints and disabled options             | Foundation `choice-field`                                              | [File formats](../../../plugins/deliverables/component/exportDialog.tsx), [Permissions](../../../plugins/computer/component/permission.tsx)                    |
| Choose with number keys or filter selected items   | Foundation `choice-list`, `choice-field`                               | [Plan review](../src/features/chat/message/ui/cards/PlanForm.tsx), [Generated controls](../../../plugins/genui/component/controls.tsx)                         |
| Change matching switches across records            | Foundation `switch-matrix`                                             | [Tool settings](../../../plugins/tools/component/component.tsx)                                                                                                |
| Toggle a setting and retry an edit                 | Foundation `setting-switch`                                            | [Notifications](../../../plugins/notifications/component/component.tsx), [Behavior](../src/features/settings/ui/BehaviorPane.tsx)                              |
| Change a setting in place                          | Foundation `setting-choice`, `setting-field`, `setting-group`          | [Appearance](../src/features/settings/ui/AppearancePane.tsx), [Model roles](../../../plugins/providers/component/roles.tsx)                                    |
| Apply a change on Enter or blur                    | Foundation `commit-field`                                              | [Dimensions](../../../plugins/deliverables/component/slides-fields.tsx), [Text](../../../plugins/deliverables/component/slides-inspector.tsx)                  |
| Select and edit a range of cells                   | Foundation `cell-grid`                                                 | [Workbooks](../../../plugins/deliverables/component/sheets-grid.tsx)                                                                                           |
| Edit headings and numeric cells                    | Foundation `number-matrix`                                             | [Presentation charts](../../../plugins/deliverables/component/slides-chart.tsx)                                                                                |
| Choose days in local week order                    | Foundation `weekday-field`                                             | [Schedule editor](../../../plugins/schedules/component/repeatFields.tsx)                                                                                       |
| Check date and time limits, including night hours  | Foundation `date-time-field`                                           | [Generated controls](../../../plugins/genui/component/controls.tsx)                                                                                            |
| Correct an exact value or adjust it by a step      | Foundation `quantity-field`, `range-field`                             | [Connection timeout](../../../plugins/mcp/component/serverDialog.tsx), [Generated controls](../../../plugins/genui/component/controls.tsx)                     |
| Hold space during the first read                   | Foundation `skeleton-form`, `skeleton-list`, `skeleton-text`           | [Session actions](../src/features/navigation/ui/SessionActionDialog.tsx), [Generated fields](../../../plugins/genui/component/presentation.tsx)                |
| Track an upload or stop a download                 | Foundation `transfer-progress`                                         | [Imports](../../../plugins/deliverables/component/importing.tsx), [Downloads](../../../plugins/deliverables/component/notices.tsx)                             |
| Add or remove fields without losing focus          | Foundation `field-list`                                                | [Connection fields](../../../plugins/mcp/component/connectionFields.tsx), [Document sources](../../../plugins/deliverables/component/provenance.tsx)           |
| Inspect or change the working context              | Foundation `context-bar`                                               | [Composer](../src/features/shell/workbench/panel/ComposerEnvironment.tsx), [Terminal](../../../plugins/workspace-console/component/terminal.tsx)               |
| Choose files or insert into the saved selection    | Foundation `insert-menu`                                               | [Message tools](../src/features/composer/toolbar.tsx), [Suggested openers](../src/features/composer/starters.tsx)                                              |
| Move between buttons, toggles and links            | Foundation `tool-strip`                                                | [Terminal](../../../plugins/workspace-console/component/terminal-tools.tsx) and [browser](../../../plugins/workspace-console/component/page-tools.tsx)         |
| Apply a mode or return to the draft                | Foundation `tool-button`, `mode-menu`                                  | [Modes](../src/features/composer/toolbar.tsx), [Models](../src/features/composer/ui/ModelPicker.tsx)                                                           |
| Move between content panels as they arrive         | Foundation `content-tabs`                                              | [Text comparison](../../../packages/ui/src/text-diff.tsx), [Generated views](../../../plugins/genui/component/renderingCatalog.tsx)                            |
| Close, pin or reorder tabs                         | Foundation `view-tabs`                                                 | [Workspace tabs](../src/features/shell/workbench/panel/DockHeader.tsx)                                                                                         |
| Open a view or revisit a tab                       | Foundation `view-launcher`, `view-menu`                                | [Launcher](../src/features/shell/workbench/panel/WorkspaceViewStack.tsx), [Tabs](../src/features/shell/workbench/panel/DockHeader.tsx)                         |
| Limit or reorder destinations                      | Foundation `nav-list`                                                  | [Session lists](../src/features/sidebar/ui/SessionList.tsx)                                                                                                    |
| Compare folder locations and preview a destination | Foundation `folder-name`, `nav-row`                                    | [Folders](../src/features/sidebar/ui/FolderRow.tsx), [Sessions](../src/features/sidebar/ui/SessionRow.tsx)                                                     |
| Browse or collapse navigation groups               | Foundation `nav-row`, `nav-group`, `arriving-text`                     | [Collections](../src/features/sidebar/ui/CollectionSection.tsx), [Titles](../src/features/shell/workbench/panel/SessionIdentity.tsx)                           |
| Read or open a record                              | Foundation `records`, `record-entry`, `record-panel`                   | [Saved reports](../../../plugins/usagereports/component/views.tsx)                                                                                             |
| Read events in order or visit their source         | Foundation `event-history`, `record-time`                              | [Document activity](../../../plugins/deliverables/component/activity.tsx), [Reviews](../../../plugins/deliverables/component/evidence.tsx)                     |
| Copy displayed values and their units              | Foundation `readout`                                                   | [Live readings](../../../plugins/genui/component/readings.tsx)                                                                                                 |
| Compare details, counts and missing readings       | Foundation `facts`, `stats`                                            | [Model details](../src/features/composer/ui/ModelPickerDetails.tsx), [Readings](../../../plugins/genui/component/readings.tsx)                                 |
| Move through a list one page at a time             | Foundation `result-pager`                                              | [Session search](../../../plugins/session-search/component/component.tsx), [Inspected items](../../../plugins/deliverables/component/inspector.tsx)            |
| Mark pages and jump to the next one                | Foundation `page-checklist`, `page-stepper`, `page-overview`           | [Rendered pages](../../../plugins/deliverables/component/renderedPages.tsx)                                                                                    |
| Keep a damaged picture identifiable                | Foundation `image`, `async-image`                                      | [Execution history](../../../plugins/trajectory/component/content.tsx), [Computer use](../../../plugins/computer/component/result.tsx)                         |
| Load and retry an image                            | Foundation `async-image`                                               | [Page previews](../../../plugins/deliverables/component/renderedPages.tsx), [Recorded images](../../../plugins/genui/component/recordedImage.tsx)              |
| Arrange visuals or inspect and save a picture      | Foundation `tile-grid`, `image-grid`, `image-gallery`                  | [Icons](../../../plugins/icon-gallery/component/component.tsx), [Brand assets](../../../plugins/brand/component/component.tsx)                                 |
| Read or copy an exact value in a line              | Foundation `inline-literal`                                            | [Brand colors](../../../plugins/brand/component/component.tsx), [Connection addresses](../src/features/connection/settings/ui/ConnectionPane.tsx)              |
| Find text and expand the matching entry            | Foundation `text-index`                                                | [Document contents](../../../plugins/deliverables/component/inspector.tsx), [Skill descriptions](../../../plugins/skills/component/lists.tsx)                  |
| Expand a record beside its actions                 | Foundation `record-disclosure`, `disclosure`                           | [Schedules](../../../plugins/schedules/component/list.tsx), [Plugins](../src/features/plugins/ui/PluginRow.tsx)                                                |
| Group history by day                               | Foundation `day-sections`                                              | [Sessions](../../../plugins/acp/component/sessionList.tsx), [Document history](../../../plugins/deliverables/component/archive.tsx)                            |
| Choose a search result with the arrow keys         | Foundation `inline-autocomplete`, `review-jump`                        | [Settings search](../src/features/settings/ui/SettingsNavigation.tsx), [Review files](../../../packages/ui/src/review-jump.tsx)                                |
| Find a recent item and check its details           | Foundation `ranked-catalog-picker`                                     | [Model selection](../src/features/composer/ui/ModelPicker.tsx)                                                                                                 |
| Choose, clear or create a destination              | Foundation `choice-menu`                                               | [Folder picker](../src/features/shell/workbench/panel/FolderPicker.tsx), [Project picker](../src/features/shell/workbench/panel/ComposerEnvironment.tsx)       |
| Work across two panes                              | Foundation `split-view`                                                | [Terminal tabs](../../../plugins/workspace-console/component/terminal.tsx)                                                                                     |
| Resize a pane without losing a draft               | Foundation `pane-split`                                                | [Sidebar](../src/ui/agent/app-shell.tsx), [Conversation](../src/features/shell/workbench/panel/ChatPanel.tsx)                                                  |
| Switch views or filter rows                        | Foundation `choice-menu`, `filter-menu`, `view-switcher`               | [Comparison modes](../../../plugins/diff/component/ChangesToolbar.tsx), [Memory filters](../../../plugins/memory/component/controls.tsx)                       |
| Copy a value directly or from a menu               | Foundation `copy-menu`                                                 | [Document links](../../../plugins/deliverables/component/live.tsx)                                                                                             |
| Move from a menu into a field                      | Foundation `more-menu`, `text-editor-dialog`, `code-menu`              | [File reader](../src/features/workspace/ui/files/FileToolbar.tsx)                                                                                              |
| Navigate a virtual file tree                       | Foundation `file-tree`                                                 | [Files](../../../plugins/file-browser/component/tree.tsx)                                                                                                      |
| Find a file and read its path                      | Foundation `file-path`, `file-result`, `file-filter`, `search-overlay` | [File browser](../../../plugins/file-browser/component/tree.tsx), [Quick open](../src/features/command/menu/ui/useWorkbenchSearch.tsx)                         |
| Browse matching lines or changed files             | Foundation `file-matches`, `file-changes`                              | [Search hits](../src/features/chat/tools/ui/ToolMatches.tsx), [Files changed in a turn](../src/features/chat/message/ui/TurnChanges.tsx)                       |
| Inspect an exact value or replacement              | Foundation `literal-block`, `literal-change`                           | [Connection](../src/features/shell/workbench/panel/ConnectionPage.tsx), [Approvals](../src/features/chat/message/ui/cards/ApprovalForm.tsx)                    |
| Compare versions and select edits                  | Foundation `edit-list`, `inline-diff`, `text-diff`                     | [Revision changes](../../../plugins/deliverables/component/changes.tsx), [Suggestions](../../../plugins/deliverables/component/suggestions.tsx)                |
| Pick and read a changed file                       | Foundation `diff-file-list`, `diff-file-header`, `patch-reader`        | [Task worktrees](../../../plugins/task-worktrees/component/WorktreePage.tsx)                                                                                   |
| Preview proposed and applied edits                 | Foundation `patch-preview`, `file-edit`                                | [Tool changes](../src/features/chat/tools/ui/ToolPreview.tsx), [Edit permission](../../../plugins/acp/component/permissionCard.tsx)                            |
| Rate an answer or add a comment                    | Foundation `rating-bar`, `rating-editor`                               | [Response feedback](../../../plugins/feedback/component/component.tsx)                                                                                         |
| Read a discussion and reply                        | Foundation `comment-list`, `comment-thread`, `comment-form`            | [Discussion](../../../plugins/github/component/discussion.tsx), [Document comments](../../../plugins/deliverables/component/comments.tsx)                      |
| Write or resume a comment                          | Foundation `review-body`, `review-note`, `review-note-editor`          | [Inline comments](../../../plugins/diff/component/useComments.tsx), [Findings](../../../plugins/github/component/changes.tsx)                                  |
| Open a page or move through its history            | Foundation `address-bar`                                               | [Browser](../../../plugins/workspace-console/component/address.tsx)                                                                                            |
| Find within a reader                               | Foundation `find-bar`                                                  | [Chat](../../../plugins/conversation-search/component/component.tsx), [Terminal](../../../plugins/workspace-console/component/terminal.tsx)                    |
| Navigate and fold changed files                    | Foundation `review-controls`, `review-jump`                            | [Diff review](../../../plugins/diff/component/ChangesToolbar.tsx), [Pull request review](../../../plugins/github/component/reviewToolbar.tsx)                  |
| Select and read an exact passage                   | Foundation `passage-reader`, `selection-bar`                           | [Research material](../../../plugins/knowledgebase/component/materialPage.tsx), [Skill instructions](../../../plugins/skills/component/component.tsx)          |
| Act on a selection or dismiss the tools            | Foundation `selection-popover`                                         | [Quote selection](../src/features/composer/ui/SelectionActionMenu.tsx)                                                                                         |
| Move or resize an object                           | Foundation `frame-canvas`                                              | [Slide editor](../../../plugins/deliverables/component/slides.tsx)                                                                                             |
| Play a path or move a graphic by hand              | Foundation `playback`, `flow`, `diagram`                               | [Generated controls](../../../plugins/genui/component/controls.tsx), [Drawing](../../../plugins/genui/component/diagram.tsx)                                   |
| Preview and select an observation                  | Foundation `metric-trend`, `plot`, `stat-switch`                       | [Usage](../../../plugins/usage/component/overview.tsx), [Generated chart](../../../plugins/genui/component/plot.tsx)                                           |
| Sort, select and copy rows of values               | Foundation `value-table`                                               | [Values](../../../plugins/genui/component/dataViews.tsx), [Chart data](../../../plugins/deliverables/component/slides-chart.tsx)                               |
| Compare rows and open their details                | Foundation `report-table`                                              | [Usage](../../../plugins/usage/component/breakdown.tsx), [Diagnostics](../../../plugins/diagnostics/component/signals.tsx)                                     |
| Inspect a share and its exact amounts              | Foundation `capacity-button`, `meter`                                  | [Context window](../src/features/chat/context-usage/ContextUsageGauge.tsx)                                                                                     |
| Recover a draft without leaving the editor         | Foundation `notice-tray`                                               | [Conversation notices](../src/features/shell/workbench/panel/FloatingComposer.tsx), [Interrupted edits](../src/features/composer/ui/UnfinishedHistoryRows.tsx) |
| Retry without losing previous results              | Foundation `notice` and `async-content`                                | [Provider selection](../src/features/plugins/ui/ProviderSelections.tsx), [Live plugin reads](../../../sdk/typescript/component/src/snapshotStatus.tsx)         |
| Read notifications and follow a result             | Foundation `update-feed`, `status-dot`                                 | [Notifications](../src/features/notifications/ui/NotificationsBadge.tsx), [connection status](../src/features/connection/settings/ui/ConnectionPane.tsx)       |
| Browse grouped rows from a button                  | Foundation `glance`                                                    | [Task overview](../src/features/shell/workbench/panel/TaskOverview.tsx)                                                                                        |
| Open content that has its own controls             | Foundation `content-dialog`                                            | [Session actions](../src/features/navigation/ui/SessionActionDialog.tsx), [GenUI](../../../plugins/genui/component/renderingCatalog.tsx)                       |
| Undo, validate or discard edits                    | Foundation `edit-bar`                                                  | [Document, sheet and slide editors](../../../plugins/deliverables/component/draft-review.tsx)                                                                  |
| Undo edits across a document and inspector         | Foundation `editor-surface`                                            | [Slide editor](../../../plugins/deliverables/component/slides.tsx), [Document editor](../../../plugins/deliverables/component/docs.tsx)                        |
| Select or edit a paragraph                         | Foundation `block-editor`                                              | [Document editor](../../../plugins/deliverables/component/docs.tsx)                                                                                            |
| Read a note and select just its contents           | Foundation `reading-block`                                             | [Tool replies](../src/features/chat/tools/ui/ToolReply.tsx), [Trajectory](../../../plugins/trajectory/component/content.tsx)                                   |
| Reach clipped content with the keyboard            | Foundation `scroll-region`, `scroll-frame`, `scroll-shadow`            | [Formulas](../src/features/chat/message/ui/markdown/MarkdownMath.tsx), [Tables](../../../packages/ui/src/table.tsx)                                            |
| Inspect a resource or follow an inline link        | Foundation `resource-link`                                             | [Sources](../../../plugins/deliverables/component/inspector.tsx), [Review](../../../plugins/github/component/checks.tsx)                                       |
| Expand and copy original text                      | Foundation `source-details`                                            | [Diagnostics](../../../plugins/diagnostics/component/signals.tsx), [Browser](../../../plugins/workspace-console/component/snapshot.tsx)                        |
| Expand a table at the current row and column       | Foundation `table-reader`                                              | [Conversation tables](../src/features/chat/message/ui/markdown/markdownComponents.tsx)                                                                         |
| Pan a diagram or select its text                   | Foundation `figure-viewer`                                             | [Diagram in a reply](../src/features/chat/message/ui/markdown/MermaidBlock.tsx)                                                                                |
| Read a document or inspect a figure                | Foundation `lightbox-dialog`                                           | [Table preview](../../../packages/ui/src/table-reader.tsx), [Diagrams](../src/features/chat/message/ui/markdown/MermaidBlock.tsx)                              |
| Ask before a destructive button runs               | Foundation `confirm-button`                                            | [Slide removal](../../../plugins/deliverables/component/slides-inspector.tsx), [Environment reset](../../../plugins/computer/component/manual.tsx)             |
| Confirm changes and return focus                   | Foundation `form-dialog`, `confirm-dialog`                             | [Project rename](../src/features/projects/ui/ProjectNameDialog.tsx), [Session delete](../src/features/navigation/public/SessionActionsMenu.tsx)                |
| Answer or fold a question                          | Foundation `request-card`                                              | [Questions](../src/features/chat/message/ui/cards/QuestionForm.tsx), [ACP permissions](../../../plugins/acp/component/permissionCard.tsx)                      |
| Review an alternative before deciding              | Foundation `decision-bar`, `split-button`                              | [Approvals](../src/features/chat/message/ui/cards/ApprovalForm.tsx)                                                                                            |
| Inspect current and pending steps                  | Foundation `steps`, `step-summary`                                     | [Plan progress](../../../plugins/plans/component/component.tsx), [Plan review](../src/features/chat/message/ui/cards/PlanForm.tsx)                             |
| Preview and jump through a reading                 | Foundation `jump-rail`                                                 | [Conversation margin](../../../plugins/turn-navigation/component/component.tsx)                                                                                |
| Follow new rows and return to the latest entry     | Foundation `reading-list`, `latest-button`                             | [Chat](../src/features/shell/workbench/panel/MessageStream.tsx), [Subagents](../src/features/chat/message/ui/SubagentsPanel.tsx)                               |
| Choose or drop a file into a form                  | Foundation `import-field`                                              | [Documents](../../../plugins/deliverables/component/importing.tsx) and [materials](../../../plugins/knowledgebase/component/materialDialogs.tsx)               |
| Drop local files onto an existing surface          | Foundation `file-drop`                                                 | [Message editor](../src/features/composer/ui/Composer.tsx)                                                                                                     |
| Preview or edit an attached text block             | Foundation `text-attachment`                                           | [Draft and message attachments](../src/features/composer/ui/ComposerAttachments.tsx)                                                                           |
| Write with attachments and a toolbar               | Foundation `draft-box`                                                 | [Main editor](../src/features/composer/ui/Composer.tsx), [Attachment preview](businessAttachments.tsx)                                                         |
| Choose a file or command while typing              | Foundation `suggestion-popup`                                          | [Completions](../src/features/composer/ui/DraftSuggestions.tsx)                                                                                                |
| Send, add instructions or stop                     | Foundation `draft-actions`                                             | [Chat toolbar](../src/features/composer/send.tsx), [Message field](../../../packages/ui/src/message-field.tsx)                                                 |
| Read and reply while a request waits               | Foundation `conversation`, `transcript`, `message-field`               | [ACP](../../../plugins/acp/component/sessionPage.tsx)                                                                                                          |
| Rate or act on a reply                             | Foundation `message-actions`, `sent-message`                           | [Message controls](../src/features/chat/message/ui/MessageBlock.tsx)                                                                                           |
| Group related steps and open a separate view       | Foundation `activity-fold`, `activity-link`, `activity-text`           | [Tool groups](../src/features/chat/tools/ui/ToolGroup.tsx), [Subagents](../src/features/chat/message/ui/SubagentRow.tsx)                                       |
| Reveal long messages and inspect actions           | Foundation `sent-message`, `activity-line`                             | [Chat](../src/features/chat/message/ui/MessageBlock.tsx), [ACP](../../../plugins/acp/component/transcript.tsx)                                                 |
| Inspect captured file and installed report reads   | Workspace `dock-review` and `dock-usage-reports`                       | [Diff](../../../plugins/diff/README.md), [Saved usage reports](../../../plugins/usagereports/README.md)                                                        |
