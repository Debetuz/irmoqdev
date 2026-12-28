# Sale

The document records a sale of goods to a customer. The number is assigned automatically (`SOT-...`).

## How to fill it in

1. Choose the **Customer** and the **Warehouse** (the default warehouse comes from the settings).
2. If the sale follows an order, set the **Customer order**: reserved goods are taken from the reserve.
3. In the **Items** table enter the item, quantity and price. Amount and VAT are calculated from the item's rate.
4. Click **Save and post**.

## What posting does

- Writes the goods off the warehouse by **FIFO** (oldest batches first) and calculates the cost.
- Increases the customer's debt and records the gross profit.
- Does not allow selling more than is in stock, taking other orders' reserves into account (for documents of the current day).

## Common errors

- **Not enough in stock** - the warehouse lacks the quantity; check balances and reserves. If several items are short, the message lists all of them.
- **No VAT under the turnover tax regime** - on the document date the company pays turnover tax. Press **Recalculate VAT**.
- **The row has no VAT rate** - on the document date the company is a VAT payer. Press **Recalculate VAT**; enter 0 for an item without VAT.
- **The tax regime is not set** - enter a **Tax regime setup** document in the **Settings** section.

Print forms: **Delivery note** and **Invoice**. A sale can be created from a purchase or an order with the **Create ... based on this** button in the source document.
