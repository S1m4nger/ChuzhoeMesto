# Architecture decision records

## ADR-001: modular monolith
Chosen to minimize hackathon deployment/integration risks. Revisit only for scale, not aesthetic microservices.

## ADR-002: no OCR/AI
Case permits a manual plate input and user confirmation flow; automated image recognition would add model deployment and error risks. Requirement 'simple verification' addressed by explicit checklist and photo review, but note this is **not automatic computer vision** and should be explained honestly to judges.

## ADR-003: no official submission integration
Generate draft and link to authenticated official МВД portal. Do not impersonate filer or claim confirmation.

## ADR-004: private admin search
Plate/address/creator lookup restricted to scoped case-management personnel, fully audited; public mass search forbidden. Default stats aggregate and thresholded.

## ADR-005: auth and data retention
Reporter account before case storage; app credentials separate from ESIA. Exact retention period to be decided with legal review; implement configurable TTL/deletion jobs rather than invent regulatory obligation.
