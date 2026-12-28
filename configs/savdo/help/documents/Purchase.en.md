# Purchase

The document records goods received from a supplier. The number is assigned automatically (`KIR-...`).

## How to fill it in

1. Choose the **Supplier** and the **Warehouse**.
2. If the receipt follows an order, set the **Supplier order** (or create the document from the order with **Create ... based on this**).
3. In the **Items** table enter the item, quantity and price. Amount and VAT are calculated automatically.
4. Click **Save and post**.

## What posting does

- Increases the stock balance and creates a **batch** - the cost of later sales is calculated from it (FIFO).
- Increases the debt to the supplier.
- Records the input VAT (if the company is a VAT payer on the document date; under another regime VAT is included in the cost).

The same document is convenient for entering opening stock. Rows can be imported from Excel or pasted from the clipboard.

Print form: **Goods receipt**.
