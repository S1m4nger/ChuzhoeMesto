# Delivery plan for the demo

The demo is a standalone web app. MAX integration and additional evidence quality checks are deferred. Plate OCR for comparison with the manually entered number remains optional. The optional admin console provides aggregate statistics. Case review and exports remain separate stages.

## 1. Core capture and draft — implemented

- Create a private draft with reporter-entered plate and description.
- The observation time is prefilled from the device clock, shown in the device time zone, and editable.
- Request location only after the user action. Offer manual address entry and a reverse-geocoded address suggestion; disclose that Nominatim receives the coordinates and IP; keep the suggestion editable and show OpenStreetMap attribution.
- Choose the report type before opening the main camera. Ordinary parking needs a plate close-up and wide view. Accessible parking also needs a rear photo and a wide view showing the accessible-space sign. Use guided automatic capture for the plate and rear and manual capture for the wide view. Provide file selection on desktop and gallery fallback on mobile. Validate format and size, preserve private originals and allow retake/replacement while the draft is editable.
- Permission denial, unavailable GPS, or geocoder failure must leave manual completion possible.

## 2. Review, complaint package, and self-submission — implemented

- Validate the facts and photos required by the report type before package preparation. The ordinary parking template requires observed circumstances.
- Show the complaint text for review, warn the user to provide truthful information, and require explicit confirmation.
- Prepare a private ZIP with TXT and HTML complaint, evidence manifest and the original photos. Keep previously prepared two-photo packages downloadable within their retention period.
- Link directly to the official МВД intake page at `https://мвд.рф/request_main`. The reporter submits personally; never imply this app filed or delivered the complaint.
- Keep reporter history with draft/package-ready/user-reported submission and response states. Clearly state that these are entered by the reporter, not confirmed by МВД.

## 3. Access isolation — implemented

- Use only synthetic or consented evidence in demos. Case and evidence access is limited to the owner.

## 4. Physical-device rehearsal — outstanding

- Verify camera startup on current iOS Safari and Android Chrome over HTTPS. Check both guides and automatic shutters, manual wide capture, permission grant/denial, retake, gallery fallback and package download/opening.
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

- A reporter can create a draft, capture or select the required photos, request location or complete manually, review the complaint, prepare/download the ZIP, open the official МВД intake page, and record their own follow-up status.
- A second reporter cannot access the first reporter's draft or evidence.
- The interface never claims an official submission or outcome. All test/demo evidence is synthetic or explicitly consented.
- Physical iOS/Android rehearsal and legal review are release checks and must be recorded before claiming the demo is fully verified.
