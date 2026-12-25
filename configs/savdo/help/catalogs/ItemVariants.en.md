# Item variants

For an item that comes in several colors, sizes or capacities: a shirt in "Red, L" and "Blue, M". Stock, cost, reserves and orders are kept separately for each variant.

## How to fill in

1. Turn on the "Item variants" option.
2. Add variants in the item card.
3. In a document row, choose the **variant** after the item. If the item has variants, choosing one is required.

## If the item already has stock

The old stock has no variant. Split it with one Inventory document:

- the item without a variant, quantity **0**;
- then one row per variant with the counted quantity and the unit cost.

## Good to know

- There is one price per item. You can change it in the row.
- Items with variants cannot be sold at the POS yet. Use the Sale document.
