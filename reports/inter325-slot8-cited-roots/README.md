# inter#325 slot-8 cited-roots — provisional run

**Status: provisional.** Committed here per cartan's live-test seq6178 ask,
for review before qbp-implementor's before-dump. Re-run and replace once
both of the following land:

1. confluent-trust#143 merges (`cth cited-roots` ships on `main`).
2. QBP's live inventory passes `store.LoadInventory`'s schema validation
   (currently blocked: `anchor PROOF-eigenratios: provenance_kind
   derivation cannot carry proof_state`).

## Provenance

- **Source inventory:** `QBP` `archive/cth-inventory/confluent-trust-inventory-v5_3.v0.3.json`
  at `origin/master` `ce0ddce`.
- **Source corpus:** QBP `proofs/` at the same commit (`ce0ddce`), 81 `.lean`
  files (`.agda` files are out of `leanlink`'s scope by design).
- **Tool:** `cth cited-roots` logic (confluent-trust#143,
  `internal/leanlink.ResolveCitedNames`), run via a one-off wrapper that
  bypasses `store.LoadInventory`'s `Validate()` call — necessary only
  because of the schema failure above, not a change to the validated
  tool's behavior.

## Headline

- **1098** cited names (`lean_theorem` / `lean_companion_theorems` /
  `theorems[].name`, deduplicated per anchor) across 349 anchors.
- **1020 resolved** — this is the proposed slot-8 before-dump root set
  (de-duplicate by FQName before handing to ClosureDump).
- **78 unresolved, 0 ambiguous.** Of the 78: 3 anchors
  (`PROOF-s3-hspace`, `PROOF-skyrmion-baryon-complete-invariant`,
  `PROOF-substrate-baryon-additive`) are the known Agda exclusions. The
  remaining ~75 are proof_file/citation mismatches — the cited name does
  not appear anywhere in the file the anchor's `proof_file` names — a
  pre-existing CTH integrity finding, not a tool gap (see cartan seq6178:
  these anchors should be treated as unverified for formal-grade use
  until fixed, and excluded from the before-dump).

## Files

- `qbp-cited-roots.json` — full machine-readable list (`[]CitedNameResolution`), sha256 `79dda239...1035`
- `qbp-cited-roots.md` — the same, as a markdown report (unresolved/ambiguous sections first)
