# Delivery plan for the demo

Scope decision: the demo is a standalone web app. A MAX bot/platform integration and new AI checks are postponed until the end. The existing optional local plate OCR remains as-is and is not a release requirement for the non-AI demo flow. An admin console is not required by the product brief.

## 1. Core capture and draft — implemented

- Create a private draft with reporter-entered plate and description.
- The observation time is prefilled from the device clock, shown in the device time zone, and editable.
- Request location only after the user action. Offer manual address entry and a reverse-geocoded address suggestion; disclose that Nominatim receives the coordinates and IP; keep the suggestion editable and show OpenStreetMap attribution.
- Require two separate evidence categories: wide view (vehicle and accessible-space sign/marking) and plate close-up. Mobile offers camera/gallery choices; desktop offers file selection. Validate supported format and size, preserve private originals, and allow retake/replacement while the draft is editable.
- Permission denial, unavailable GPS, or geocoder failure must leave manual completion possible.

## 2. Review, complaint package, and self-submission — implemented

- Validate required case facts and both photo categories before package preparation.
- Show the complaint text for review, warn the user to provide truthful information, and require explicit confirmation.
- Prepare a private ZIP with TXT and HTML complaint, evidence manifest, and both original photos. PDF is not required for the stated demo.
- Link directly to the official МВД intake page at `https://мвд.рф/request_main`. The reporter submits personally; never imply this app filed or delivered the complaint.
- Keep reporter history with draft/package-ready/user-reported submission and response states. Clearly state that these are entered by the reporter, not confirmed by МВД.

## 3. Automated checks and access isolation — implemented

- Browser/API smoke scenarios cover photo add/delete/reupload, draft edit/reload, package preparation/download, manual status updates, permission-denied fallback, and privacy boundaries.
- API checks cover authentication, owner isolation, private uploads, finalization, exports, and CSRF/session behavior.
- Use only synthetic or consented evidence in demos. No public evidence URLs or cross-reporter access.

## 4. Physical-device rehearsal — outstanding

- Verify the camera/gallery chooser and file upload on current iOS Safari and Android Chrome, including actual camera capture, permission grant/denial, retake, and package download/opening.
- Record OS/browser versions and any device-specific behavior. Browser emulation is not a substitute for this check.
- Time a full synthetic/consented run and compare it with the 60–90 second target.
- Have a legal reviewer confirm the false-report warning and confirm the correct official submission destination/terminology for the target region.

## 5. AI quality checks — do last, deferred

- First validate the existing browser-local plate OCR on representative, consented images; collect exact-match, false-positive, and unreadable rates.
- Then consider sign/marking visibility checks. Define confidence and retake behavior before selecting or adding a model.
- Keep all model output advisory, user-reviewed, and unable to establish guilt or silently overwrite user input. Do not send photos or plate data to an unapproved AI provider.

## 6. MAX — out of the demo scope

- No MAX bot or Mini App integration is needed for this demo. Revisit only if the product owner or hackathon requirements change.

## Demo acceptance

- A reporter can create a draft, capture/select both guided photos, request location or complete manually, review the complaint, prepare/download the ZIP, open the official МВД intake page, and record their own follow-up status.
- A second reporter cannot access the first reporter's draft or evidence.
- The interface never claims an official submission or outcome. All test/demo evidence is synthetic or explicitly consented.
- Physical iOS/Android rehearsal and legal review are release checks and must be recorded before claiming the demo is fully verified.
