<!-- Qölda tahrirlanmaydi: telegram/vX.Y.Z.md, keyin go run ./tools/tgpost -news -->

# IrmoqDev news

<p align="center">
<kbd><a href="README.md">Ўзбекча</a></kbd>
<kbd><a href="README.uz-Latn.md">Özbekça</a></kbd>
<kbd><a href="README.ru.md">Русский</a></kbd>
<kbd><b>English</b></kbd>
</p>

What changed in each version, in plain language. Download: [Releases](https://github.com/Debetuz/irmoqdev/releases). Full technical list (in Uzbek): [CHANGELOG.md](../../CHANGELOG.md).

## 0.74.2 (2027-01-02)

This version has no new features, only fixes

- A computer connected with a code can now save documents. Its numbers used to clash with the server's, so even the first sale failed. Numbers now look like SOT-K1-2027-000001. Reconnect computers linked on 0.74.0 or 0.74.1
- Connecting a new computer to a base that has long been in use is no longer refused
- If you changed only formatted text or a picture in a document and leave without saving, the program now warns you. These changes used to be lost silently
- Giving the document's Files section its own name no longer hides the file list
- When a site or bot calls an HTTP service with different parameters, it no longer gets the reply of an older request
- Gemini usage is shown in full: the model's thinking tokens are counted too

Note: the ready-made Savdo has no exchange plan yet; you add one in the Configurator.

Back up your database before updating.

## 0.74.1 (2027-01-02)

This version has no new features, only fixes

- In Savdo, connecting a new computer with one code now works. It used to be refused with "this base already has your records" because of the main organization and price type the program adds itself. They are now replaced with the server's
- If a script misspells a query result column, the check now says so. The value used to stay empty and the result was wrong
- Even a tiny change to the time in an approved document no longer passes with the old approval

To connect with a code, both computers need version 0.74.1.

Back up your database before updating.

## 0.74.0 (2027-01-02)

- Databases on two computers are linked with a single code. In the main one choose "Connect a computer", then paste the code into "Connect to the main base" on the second computer. No login or password to type. The code works once, for 24 hours
- Databases synchronize by themselves: every few minutes or hours, every day at set times, or when the program opens. If the connection drops, the program tries again on its own
- When you connect a new computer, the lists that came with the program are not duplicated. If it has records you typed or imported from Excel, nothing is deleted
- On a server without a screen (Docker, VPS) the first administrator's password is read from a file
- Updating the program no longer stops when an antivirus is checking the file at that moment

To link databases, the program needs an exchange plan, and both computers must run the same version.

Back up your database before updating.

## 0.73.1 (2027-01-02)

This version has no new features, only fixes

- The phone robot no longer records an order for a total the caller has not heard: if the calculation is late, it recalculates and says the new total
- The phone robot no longer says an item with a color or size is out of stock when it is in the warehouse
- Before the AI assistant sends a request to an address marked as changing data, the confirmation window now shows the payment amount too. If the amount changes after you confirm, nothing is sent
- The program opens even if the WebView2 folder next to it is damaged: in Edge, Chrome or a regular browser

**Before you update.** If the Launcher is open to the network and has no password, it can now be managed only on its own computer. To sign in from another one, first open 127.0.0.1 on that computer and set a password.

Back up your database before updating.

## 0.73.0 (2027-01-02)

- A Telegram broadcast can be written separately in each language: every customer gets the text in their own
- An external address can be marked as changing data: the AI assistant sends a request there only after you confirm it
- If the window is closed before it loads or WebView2 does not start, the program no longer crashes; if needed it opens in Edge, Chrome or your regular browser
- Report filter fields no longer shrink on a phone, and more of them fit in a row on a wide screen

**Check before updating.** A report written in the query language now opens only for users who can read every register, document and catalog it takes data from. The check in the Configurator shows which role lacks which right.

Back up your database before updating.

## 0.72.2 (2027-01-02)

This version has no new features, only fixes

- When a document moves to another department, people in the old one no longer see its approval comments or who is editing it
- The menu and the API description show a user only the reports, catalogs and actions they are allowed to open
- If an external program sends a record id in capital letters or without dashes, the record is found and the file is attached to the right document
- A user who sees ledger entries only for their own counterparty no longer gets an empty list
- A file with passwords cannot get into the finished program through a link in the configuration folder
- If two bases fix the same loop of groups at the same time, the list of conflicting edits keeps a single record

Back up your database before updating.

## 0.72.1 (2027-01-02)

This version has no new features, only fixes

- A report period covers the whole last day and adds no extra day: a movement in the last second of the day could be missed before
- When two people move groups into each other at the same time, the groups no longer disappear from the list
- The rule for changing document files is also checked at the moment of writing: if the period is closed at that moment, the file stays as it was
- When a file is added or deleted, the list is updated in other windows right away
- The Telegram bot writes in the language chosen at the time of sending: if the customer switched languages, the message does not go out in the old one
- Fake login attempts no longer fill up memory
- A request that arrives incomplete is not carried out silently: the program reports the error

Back up your database before updating.

## 0.72.0 (2027-01-02)

This version fixes errors in data exchange, reports and the Windows service

- A database restored from a copy by hand no longer loses changes in exchange, even if the connection drops
- If Gemini or a similar AI service is busy for a moment, the program repeats the request by itself
- A report no longer includes a movement from the first moment of the next period: it used to appear in both periods
- Moving the program to a Windows service no longer requires the phone robot password again
- If secrets stop opening after a Windows password change, entering them again is enough
- One person sets the first Launcher password: anyone trying at the same time is refused
- The window opens even if the program name is written in only one language
- An amount with a capital letter in its name is no longer lost when translated to another chart of accounts

Back up your database before updating. Update every database in the exchange.

## 0.71.0 (2027-01-02)

A phone robot talks to the customer and writes a draft order

- The robot speaks Uzbek and Russian and takes prices and stock from the database
- An order is written only after the customer hears the total and agrees
- You can try it with a microphone, no phone number needed
- In Savdo the robot is ready: add an internet number (SIP) and an AI key
- A database restored from a backup loses no data in an exchange
- A damaged backup no longer pushes out the good ones
- Lists and reports open quickly on large databases
- Safer sign-in, and Savdo messages in 4 languages

The robot has not been tested with a real phone operator yet: turn on call transfer to a salesperson first.

Important: installing from a file does not work in 0.70.0. Replace the program file by hand or run `Dastur.exe -update yangi.exe`.

Back up your database before updating. Update every database in the exchange.

## 0.70.0 (2027-01-02)

The Telegram bot talks to each customer in the language they chose, and access rights and sign-in are better protected

- The bot asks for a language on /start and remembers it. Change it any time with /til
- Turn off a bot language you do not need in the system settings, Telegram page
- Hidden fields and restricted ledger entries no longer show up anywhere
- Password guessing is stopped after 5 wrong attempts
- A file attached to a posted document cannot be deleted
- A period ending on 31.12 now includes the documents of 31 December
- Savdo: sales post quickly even with a long history
- In a narrow window a form reduces its number of columns by itself

Important: an .exe built earlier may contain a file with passwords. Check it with `irmoq unpack` and change the passwords if the file is there.

Back up your database before updating.

## 0.69.0 (2027-01-02)

Reports are prepared entirely in the Configurator: preview, names, charts, subtotals and filters

- Preview a report on real data before saving it
- Pick columns from a list, name them in 4 languages, change the order with ↑↓
- Pick from a list which journal or report opens when a row is clicked
- Up to 6 measures on one chart: bars, lines, areas
- Every group has a subtotal and can be collapsed. Screen, CSV and Excel match
- Filter conditions: not equal, in list, contains, greater, less, empty
- A cashier cannot type in the fiscal confirmation of a receipt by hand
- Whole-number expenses are now negative, so totals of such reports will change

Back up your database before updating.

## 0.68.1 (2027-01-01)

This version fixes errors that could lose data or affect access rights

- A list refresh no longer wipes the receipt being entered at the cash desk
- While you are typing a date in a document, an automatic calculation does not erase it
- No new work starts while the application is updating: before, it was cut off halfway
- A cancelled task no longer writes anything to the database
- Exchange between databases now carries over the "based on" link between documents
- Stricter checks that an employee sees only the rows allowed to them
- The Configurator saves several files together: a failure does not leave half of them new
- `irmoq check` warns when a script may reveal a hidden field

If your databases exchange data, update both. Back up your database before updating.

## 0.68.0 (2027-01-01)

Print forms are prepared entirely in the Configurator, queries are faster, access rights are stricter

- Preview a print form on a real document before saving it
- Add a logo or a product photo to a form, merge cells, repeat the table header on every page
- Upload an existing Excel form and turn it into a layout
- Price tags and labels: catalogs now have print forms too
- The Scripts tab keeps all the code of an object in one place
- A query accepts a list or a table. In Savdo, filling in prices for 1,000 items is now instant
- A photo opens only for those who can see the record, and a hidden field stays hidden even if an employee has two roles
- On exit the application waits up to 10 seconds for background work to finish

Back up your database before updating.

## 0.67.0 (2027-01-01)

Orderly exchange between several databases, a fuller chart of accounts, safer saving

- One database in an exchange is marked as the center: if a record was changed in two databases, the center's version is kept and the replaced value stays visible in a list
- Off-balance accounts: a one-sided entry for leased equipment or goods in custody
- Clicking an account field opens the chart of accounts as a tree with search by code or name
- In document lists a single click selects a row, a double click opens it, and the buttons act on the selected row
- A form button can repeat by itself: for example, a rate or a balance is refreshed every minute
- Report totals are now included in Excel and CSV files as well
- Data typed while saving is no longer lost, and Configurator files survive a power cut

Update databases that exchange data together. If there are three or more, mark the center first: without it the exchange stops.

## 0.66.0 (2026-12-31)

See where a script slows down, and open an existing query in the query builder

- The measure button shows how many times each line of a script ran and how long it took. Nothing is written to the database
- An existing query from a report or a script opens in the query builder, can be changed and goes back to its place
- Shift+Alt+F tidies up code indentation, and there are ready-made snippets for conditions, loops, movements and queries
- If a date is only partly entered, the application says so: previously such a date silently disappeared
- On exit the application waits for a running scheduled job, and if it does not finish in time, the reason is kept in the job history
- On a slow connection the choice list no longer reopens by itself and covers the next field

## 0.65.0 (2026-12-31)

The application warns about errors in advance, and you set the rules

- Before a document is deleted or unposted, the application checks a condition: for example, a customer with sales cannot be marked for deletion
- When a new document is opened, a script fills in its fields
- If a field name is misspelled in a script, the Configurator shows the line and the correct name
- The debugger now works in every script: step line by line, go into modules, inspect variables
- A new register is added right in the Configurator with one button
- A month with an unposted document cannot be closed: the application names the exact document
- When an employee with limited rights saves a document, the account and the source document are no longer lost

**Read before updating**
If closing a month is refused, post the document named in the message or mark it for deletion. Previously such a month was closed without that document

## 0.64.1 (2026-12-30)

This version fixes errors in access rights and scripts

- If a website or a bot repeats the same request, the response no longer contains fields that are now hidden
- If a record has been deleted completely or is now restricted, the website or bot gets a clear message and no second record is created
- Division by zero in a script no longer passes silently in one more case, and the message shows the line
- An excessively long number format in a script gives a clear error instead of a wrong result
- Taking part of a text works the same way in SQLite and PostgreSQL

**Read before updating**
If a configuration has a fraction where a whole number is required and it is included through `<<`, the application no longer opens it and shows the line with the error. Previously the number was rounded without warning

## 0.64.0 (2026-12-30)

One button now shows which entries a document has made

- The Dr/Cr button opens the accounting entries and register movements of a document in one window, both from the list and from the document itself
- In an application without accounting the same button is called Movements
- At the cash desk, pressing Enter while search is open over the payment window does not post the receipt
- While any window is open, Ctrl+S and Ctrl+Enter do not touch the document behind it
- If an Excel file has columns with the same name, they are told apart by number
- If two servers work with one database, an exchange does not send a half-finished document

We recommend this update to everyone who works at a cash desk

## 0.63.6 (2026-12-30)

This version fixes errors in access rights and Excel import

- An employee with some fields hidden can now add a new customer or item
- The value of a hidden field is not shown in error messages either
- If an employee's login is deleted and another employee is created with the same name, the old settings are not passed on
- During an Excel import the old file is no longer written while the new one is being read
- All action names in the document history are in plain language

**Read before updating**
In Savdo a storekeeper can now post documents only with today's or a later date, and cannot unpost or change a posted document. Give this right to a trusted employee through a separate role

## 0.63.5 (2026-12-30)

This version fixes errors in month closing

- If another employee posts, unposts or edits a document of the month while it is being closed, the application notices and repeats the calculation with the new data
- Even if the month is closed at 10:00, documents from that evening are included
- Undoing a month closing does not change a lock date that another user has just set
- If two documents closed the same day, only the last one reopens the period

**Please check**
If the time of your month-closing document is earlier than 23:59, check that later documents of that day were included. The update does not recalculate months closed earlier

## 0.63.4 (2026-12-29)

- 50,000 pasted from an English Excel or loaded from CSV no longer becomes 50. The application works out the number format from the other numbers in the table, and asks you if it cannot: 50000 or 50
- Calculation entries are neither written to nor removed from a closed period before the lock date: recalculation, unposting and edits are refused
- PostgreSQL: while the month-closing document is being edited, other employees can post documents without waiting
- The Configurator tree now also shows BI charts, datasets, exchange plans, scheduled jobs, update handlers and document extensions

**Please check**
If you pasted rows from an English Excel before, check their amounts: they may have been written 1,000 times smaller. The update does not fix old records

## 0.63.3 (2026-12-29)

- Savdo can now be downloaded ready to use: Savdo-windows-amd64.zip. Unpack the archive into a folder and run Savdo.exe, no server or internet needed. Free of charge
- The archive contains short instructions (OQING.txt, in Uzbek): first steps and how to update
- If you build a new application with an AI assistant, at the end it offers a short text for showing it in the group. Nothing is sent automatically: you read the text and post it yourself if you wish

**When you open Savdo for the first time**
First enter the document that sets the tax regime in the Settings section: without it receipts, sales and cashier receipts cannot be posted

## 0.63.2 (2026-12-29)

- If a receipt is moved to a later date, reduced or unposted, the application says from which day, what and how much is short
- In the English interface amounts and quantities became 1,000 times smaller on saving (50 instead of 50,000). Fixed
- Month closing, transfers between charts of accounts and payroll recalculation write the correct amount even if they coincide with another document
- If the network goes silent with a PostgreSQL database, other people's work is not held up for long
- Savdo 2.1: the tax regime is stored with a date, so reposting an old document does not recalculate it under the new regime
- Savdo: if several items are short in a sale, all of them are listed in one message
- Savdo: a receipt of the second organization uses its own VAT rate

**Before updating**
1. After moving to Savdo 2.1, first enter the document that sets the tax regime: without it receipts, sales and cashier receipts cannot be posted
2. If you worked in the English interface, check documents with amounts from 1,000 to 999,999: the update does not fix what was saved incorrectly before

## 0.63.1 (2026-12-29)

- The chart of accounts now contains only the list of accounts, so the one you need is easier to find
- The trial balance has moved to its own page, opened with the Trial balance button above the chart. Group totals and the balance date are there too

You do not need to change your configuration. If you are updating from version 0.62.0 or earlier, first read the "Before updating" section for version 0.63.0.

## 0.63.0 (2026-12-28)

- Editing a posted document is now a single indivisible operation: either everything is written or nothing changes
- If the edit is rejected, the connection drops or the application stops, the document, stock and cost stay as they were
- While one person is saving a document, others do not see a half-finished state in lists and reports
- Posted documents are saved faster: a 100-row document in a PostgreSQL database takes 45 milliseconds instead of 115
- If saving fails, the message says what state the document is in and what to do next
- If the cost of a sale recorded at the same moment as a receipt becomes outdated, the application now knows it and asks for reposting

**Before updating**
1. Very slow documents: if saving takes longer than 4 seconds in SQLite or 15 seconds in PostgreSQL, the edit is not written. Unpost such a document, change it and post it again
2. If many people edit posted documents with exactly the same items at once in a PostgreSQL database, saving may be slower than before
3. If a register in an SQLite database has a `type: uuid` dimension, do not update yet from version 0.60.3 or earlier. Savdo and Korxona have no such dimensions

## 0.62.0 (2026-12-28)

- An approval applies to exactly the version of the document that was reviewed: a document changed later cannot be posted under the old approval
- If the connection drops or the application stops while a posted document is being edited, it does not stay a draft: the application restores it or puts it on a list with the reason
- If reposting stops, everyone can see it and knows whom to contact
- Even if someone edits a document while databases are exchanging data, the other database receives the correct state
- Journals have the same menu as document lists: post, copy, print form, history, mark for deletion
- Journals fit a laptop screen, and documents marked for deletion stay in place, crossed out
- Document forms are more compact, and you can set the spacing between blocks

**Before updating**
1. If a document that requires approval has been approved or submitted but not yet posted, it must be submitted again after the update. Post such documents beforehand if you can
2. If a register in an SQLite database has a `type: uuid` dimension, do not update yet from version 0.60.3 or earlier: an old balance written in capital letters may not be found. Savdo and Korxona have no such dimensions

## 0.61.0 (2026-12-28)

- Employees see only what they are allowed to: restricted names no longer appear in print forms, Excel, reports, history or error messages
- When an employee is removed or disabled, their open window loses access immediately and Telegram messages stop
- If stock is short, all the short rows are listed in one message
- More accurate stock: documents posted at the same time cannot drive a balance negative
- Savdo: printing of cash receipt and cash payment orders, and an invoice form in four languages
- On the cashier screen an item whose price has not loaded yet can no longer be sold for zero
- If setting up a new database is interrupted halfway, no half-finished database is left behind

**Before updating**
1. Application developers should run `irmoq check` and `irmoq test`: the check is stricter, and errors that went unnoticed will now show up
2. Some employees need to reconnect their Telegram chat: chats connected before users and passwords were set up no longer work
3. External programs connected to IrmoqDev must encode values in the address correctly (URL encoding), otherwise the request is rejected
4. If a register in an SQLite database has a `type: uuid` dimension, do not update yet: an old balance written in capital letters may not be found. Savdo and Korxona have no such dimensions

## 0.60.3 (2026-12-27)

- The top bar works properly on tablets and in narrow windows: the System and Home buttons stay visible even if the application name is long
- On the first start with a new empty database, the application clearly tells you what to do
- For application developers: `irmoq check` now finds invalid values in report styling and choice filters, and modules that import each other in a circle. A configuration with such values no longer loads, so run `irmoq check` before updating
- For application developers: `irmoq mcp` shows every object type of the configuration

## 0.60.2 (2026-12-27)

- Reducing a posted receipt no longer drives stock negative: if the goods are already sold, the change is refused
- The application no longer freezes when many people post documents at the same time (PostgreSQL database)
- Entering a number cell selects the old value, so the new number replaces it
- Debt and reservation reports show the latest state every time they are opened
- Documents cannot be written to a closed period, and changing a password ends old sessions
- For application developers: a report grouped by a constant, such as `GROUP BY 'Total'`, now fails the check. Run `irmoq check` before updating

## 0.60.1 (2026-12-27)

- Mark for deletion now takes one click: if the document is posted, it is unposted automatically with no extra question
- A marked document stays in the list, crossed out, and the mark can be removed. If you do not need such documents, hide them in the More menu
- A receipt can be unposted even if the same batch received more goods later. It is refused only if goods from that batch have already been issued
- Save and post is now the first button of a document, next to Save and Post and close

## 0.60.0 (2026-12-27)

- A document can be saved before it is complete: the rows you entered are kept and you fill in the rest later
- Save tells you which fields are still empty, while Post requires all of them and highlights empty cells in red
- Unfinished documents are marked as incomplete in lists and journals
- An amount that was not entered is no longer printed as zero
- Enabled separately for each document type: `incomplete_drafts: true`. If you do not enable it, nothing changes

## 0.59.0 (2026-12-27)

- Handier lists: the New button comes first on the left, Post is always visible, a filter applies as soon as you choose it
- A page for posting many documents at once by period and type
- If a backdated issue leaves stock short, the application warns you right away
- Finer access rights: posting, unposting, editing posted documents and backdating are granted separately
- You can see who is editing a document
- The application names the exact document that prevents a marked record from being deleted
- The time of a backdated document is set by a rule
- Reposting touches only documents whose result depends on order, separately for each warehouse if you wish
