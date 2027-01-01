<!-- Qölda tahrirlanmaydi: telegram/vX.Y.Z.md, keyin go run ./tools/tgpost -news -->

# IrmoqDev news

<p align="center">
<kbd><a href="README.md">Ўзбекча</a></kbd>
<kbd><a href="README.uz-Latn.md">Özbekça</a></kbd>
<kbd><a href="README.ru.md">Русский</a></kbd>
<kbd><b>English</b></kbd>
</p>

What changed in each version, in plain language. Download: [Releases](https://github.com/Debetuz/irmoqdev/releases). Full technical list (in Uzbek): [CHANGELOG.md](../../CHANGELOG.md).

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
