# Delivery plan: easiest to hardest

The plan below incorporates the «ЧужоеМесто» brief provided by the product owner. Ship one stage at a time, preserve reporter privacy, and do not present an unverified report as a proven violation. Current implementation status is noted so work starts at the first incomplete stage.

## Stage 0 — Baseline and acceptance (small)

**Status: mostly complete.** Read and update the complete product scope in `docs/00-scope.md`. Keep CI, synthetic test data and the current private reporter flow as baseline. Resolve decisions listed in the scope before choosing external services or MAX behavior.

**Acceptance:** requirements, current behavior and non-goals are documented; tests continue to run without live official services.

## Stage 1 — User-facing clarity and legal warning (small)

**Status: implemented, legal wording still needs review.** The draft form and final confirmation now warn that a knowingly false report of a crime may carry liability under Article 306 of the Criminal Code; the user must confirm they personally checked the materials. The wording is intentionally scoped and does not say that every mistaken parking report is a crime. Make clear that the app prepares materials and does not submit them.

**Acceptance:** warning is visible before package confirmation; it is accessible on mobile; user must acknowledge it; no unsupported legal guarantees or claims of official receipt appear.

## Stage 2 — Capture flow, time and photo quality basics (small–medium)

**Status: partial.** Two photo categories and mobile camera/gallery UI exist. Validate actual iOS/Android behavior and improve guidance/retake path. Clarify whether capture time is recorded by the app or entered by the reporter; preserve timezone and allow correction. Add non-AI checks for file integrity, minimum dimensions, and obvious unusable input if not already covered.

**Acceptance:** both image roles are required; camera/gallery choice works on supported real devices; desktop uses file selection; capture time/time zone is clear; camera/location denial still permits manual completion; original evidence remains unchanged.

## Stage 3 — Address resolution and location provenance (medium)

**Status: first reverse-geocoding slice implemented.** After the user requests location, the app sends coordinates to OpenStreetMap Nominatim to suggest an approximate address. The UI discloses that coordinates and device IP go to the provider, shows OpenStreetMap attribution, keeps the address editable, and preserves manual entry if lookup fails. This public service is suitable only for low-volume, user-triggered requests; confirm deployment volume and provider choice before production, and keep a way to switch providers. Never make geolocation mandatory.

**Acceptance:** notice precedes location access; resolved address is editable and attributed as an estimate; manual address works if permission, GPS, network, or geocoder fails; precise coordinates are sent only after the user requests location and sees the disclosure.

## Stage 4 — AI-assisted plate and sign checks (medium–large)

**Status: first plate OCR slice implemented; sign detection remains.** Tesseract.js runs in the browser on the selected close-up and reads a Russian plate candidate. The user explicitly starts recognition, sees OCR confidence and comparison with the manual value, and chooses whether to copy the candidate. Worker, WASM and language models are served from the app; the photo is not sent to an OCR provider. This does not yet detect the plate region automatically or check the wide photo for a sign/marking. Validate OCR quality on representative, consented photos before treating the feature as useful.

**Acceptance:** model output includes confidence and clear uncertainty; mismatch/unreadable/low-confidence results offer correction or retake; no automatic guilt decision or automatic filing; model cannot silently overwrite the manually entered plate; original photos are preserved; tests include blur, glare, skew, night images, Cyrillic plate symbols, absent sign, false positives and privacy boundaries. Benchmark on consented/representative images and record limitations.

## Stage 5 — Statement and export completeness (medium)

**Status: partial.** Editable facts and description, preview, TXT/HTML and a private ZIP already exist. Compare generated text with the brief and determine whether PDF is required for the demo. Include confirmed time/time zone, address, coordinates when consented, manual and OCR plate values as appropriate, and evidence filenames; avoid public photo URLs.

**Acceptance:** preview matches exported text; facts are editable before confirmation; both originals and a manifest are included; formats open on desktop/mobile; no private storage keys leak; expiration is communicated; export is authorized and audited.

## Stage 6 — Case history and user-reported outcomes (medium)

**Status: basic flow implemented.** Verify that history clearly presents draft, package-ready and user-reported submission/response states, including dates and distinction from official acknowledgment. Add event/timeline detail if the existing list is insufficient.

**Acceptance:** reporter sees only their cases; status transitions are consistent; user-reported status is explicitly labeled and never presented as agency-confirmed.

## Stage 7 — MAX Mini App and bot instructions (large/platform-dependent)

**Status: not implemented.** First make the web flow platform-ready. Then integrate MAX launch/identity according to the official platform contract. If the approved hackathon scope includes a bot, add an authorized message with package/instructions only after explicit user action and with safe delivery/retry semantics. Keep the standalone web route working.

**Acceptance:** documented demo shows Mini App entry and return path; platform identity is validated server-side; no tokens or personal evidence appear in client logs; bot confirms only delivery it can actually verify; submitting an official complaint remains a user action.

## Stage 8 — Real-device, security and demo rehearsal (largest release gate)

**Status: automated browser/API scenarios exist; physical devices and the revised complete scope remain to be verified.** Test current iOS Safari and Android Chrome, permissions denied/granted, slow/offline upload, export opening, accessibility, authorization boundaries, retention, and MAX if integrated. Measure the 60–90 second target using a reproducible synthetic/consented scenario.

**Acceptance:** successful two-account isolation tests, no leaked private media, truthful status language, recorded device/browser versions, complete end-to-end demo, and measured timing/limitations.

## Hackathon demo acceptance

- Reporter opens the standalone web app (and the MAX Mini App demo if agreed), creates a case, captures/selects the two guided photos, and reviews editable facts.
- Location denial and manual address work. OCR/sign check behavior is demonstrated with both a confident and uncertain case, without asserting guilt.
- The user sees the legal warning, confirms, downloads the package and gets clear instructions for self-submission.
- Reporter history shows only user-entered outcome states; a second reporter cannot access the first reporter's case or evidence.
- All demos use synthetic or explicitly consented evidence. No fake official submission receipt, bot delivery, or legal outcome is shown.

## Metrics

Measure median creation time against the 60–90 second target; completion and retake rates; OCR exact-match and false-positive/false-negative rates on an approved dataset; geocoder fallback rate; package success; mobile-device failures; and API p95. Record sample sizes and methodology rather than inventing targets/results.
