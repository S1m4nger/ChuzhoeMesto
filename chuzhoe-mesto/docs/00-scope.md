# Scope, MVP and non-goals

## Product brief

«ЧужоеМесто» is a mobile-first web app, intended to be connectable to a MAX Mini App, that helps a witness document a possible parking violation in a space reserved for people with disabilities in about 60–90 seconds. The reporter captures a wide photo of the car and the accessible-space sign or marking, then a close photo of the plate. The app records time, requests location permission, helps establish the address, checks evidence quality, and prepares a structured complaint package for the reporter to review and submit through an official channel.

The app must describe an alleged or possible violation, never decide guilt. A photo, OCR result, or model score is not a legal finding. Filing remains a human action; the app does not impersonate the reporter or claim that an authority received or accepted a complaint.

## User journey and requirements

1. Reporter opens a responsive web app, with a future MAX Mini App adapter.
2. Guided capture asks for two distinct photos: vehicle with sign/marking, then close-up of the registration plate. On iOS and Android the user can choose camera or gallery; on desktop they choose a file.
3. The app records capture/report time and offers geolocation with permission. It resolves coordinates to an address when a configured geocoder is available and always allows manual address entry/correction.
4. Image checks report whether a plate-like region is detectable/readable and whether the required sign/marking is likely visible. OCR compares the detected plate text with the reporter's manual entry. The reporter can correct the text or retake the photo. Low confidence is a warning, not an automatic legal conclusion or silent rejection. The original evidence is retained unchanged.
5. Reporter reviews and edits the facts, sees the generated statement, and explicitly confirms the package.
6. The app prepares a structured export containing the statement and evidence. The reporter submits it personally through the selected official channel. No automatic filing or success claim.
7. Reporter can see past cases and self-reported states (draft, package prepared, submitted by reporter, response recorded).
8. The future MAX integration can open the Mini App and send the reporter the prepared package/instructions through an authorized bot flow. It must not silently send a complaint on the reporter's behalf.
9. Before confirmation, show a plain-language warning to provide only truthful, personally verified information and that knowingly false reports may have consequences. Final wording requires legal review.

## Roles

- `reporter`: create/edit own drafts, add evidence, review/export, and self-report submission/outcome.
- `moderator`: future scoped queue and review; cannot submit to МВД as another person.
- `analyst`: future aggregate, privacy-preserving statistics only.
- `admin`: future scoped operations and role assignments with audit; no unrestricted bulk export by default.
- `superadmin`: future protected bootstrap/role management only.

## Delivery stages

The ordered implementation plan is in `docs/08-delivery-plan.md`. The demo is a standalone web app; MAX integration and new AI checks are deferred until the end. The reporter flow covers login, manual case facts, two private photo categories, optional coordinates with an editable reverse-geocoded address suggestion, editable observation time, review, TXT/HTML/ZIP export, direct link to the official МВД intake page, and user-reported outcome statuses. A first browser-local plate OCR and the legal warning are also present, but OCR is not needed to accept the non-AI demo flow. Remaining release checks are physical iOS/Android validation and legal review; production use of public Nominatim also requires confirming volume and provider-switch arrangements.

## Definition of done

- A reporter can complete the guided two-photo flow on desktop, iOS and Android; the camera/gallery choices work on real devices.
- Time and location provenance is clear; location permission is optional and address can be entered or corrected manually.
- Image/OCR checks expose confidence and their limits, allow user correction/retake, and never label a person guilty or alter source photos.
- A reporter can review an editable statement and download a reproducible package with text and original photos; a second reporter cannot access it.
- History accurately distinguishes local preparation and user-reported submission from an official receipt or response.
- The warning appears before confirmation; final legal wording is reviewed.
- For this demo, MAX bot/platform integration is explicitly out of scope; no fake bot delivery or official acknowledgment is shown.
- Tests use synthetic or consented media, verify authorization and error cases, and do not call live official services.

## Non-goals and safeguards

- No automatic judgment of a violation, guilt, or penalty; no facial recognition or public lookup of vehicle owners.
- No automatic complaint filing and no representation that a message was received by МВД/GИБДД.
- OCR is a quality aid only. It cannot establish that a plate is genuine, belongs to the pictured vehicle, or proves a violation.
- Do not send photos, plate text, exact coordinates, or reporter identity to an unapproved third-party AI/geocoding provider. Prefer local/self-hosted processing; document any later exception and obtain explicit consent.
- No public map of precise reports, raw-data resale, or unscoped staff access.

## Open product decisions

- Legal review of the false-report warning and confirmation that the МВД intake destination is appropriate for the target region.
- Benchmark the existing browser-local plate OCR on representative, consented Russian photos and consider sign/marking detection after the non-AI demo flow is complete.
- Before production geocoding, confirm Nominatim's usage limits are suitable or switch to an approved provider; keep manual address as fallback.
- Obtain legal review of the warning about knowingly false reports and define when/where it is displayed.
