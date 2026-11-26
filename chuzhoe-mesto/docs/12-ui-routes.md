# Screens and routes

| Route | Audience | UI |
|---|---|---|
| `/` | everyone | product intro, safety and CTA |
| `/login`, `/register` | public | login, signup |
| `/new` | reporter | choose ordinary or accessible parking, capture or upload two or three photos accordingly, and confirm the plate before saving |
| `/cases` | reporter | private history, states, sorting by date |
| `/cases/:id` | owner | case details, correction, draft preview and ZIP export |
| `/admin` | admin/global | Dashboard with date, address and radius filters, audited access and daily/status breakdown |
| `/admin/cases` | staff | table, search by plate/address/creator, sort, filter, pagination |
| `/admin/cases/:id` | staff | evidence viewer, completeness, audit-visible action panel |
| `/admin/exports` | permissioned staff | exports/jobs/history |
| `/admin/audit` | audit role | append-only events |

## UI components
StepWizard, CameraCapture, GPSConsent, PlateRecognition, EvidenceChecklist, ComplaintPreview, StatusTimeline, DataTable, ColumnChooser, FilterBuilder, SavedViews, StatsCards, DownloadModal, SensitiveAccessReasonModal, PermissionGuard, ErrorBoundary.

## Responsive design
Reporter screens mobile first. Admin desktop optimized but responsive. Visual states for loading/empty/error/success, keyboard navigation, semantic labels and clear focus. Do not display personal data in toast messages or browser title.
