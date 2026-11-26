CREATE INDEX cases_search_plate_idx ON cases (
    (translate(plate_normalized, 'ABEKMHOPCTYX', 'АВЕКМНОРСТУХ')),
    created_at DESC,
    id DESC
) WHERE deleted_at IS NULL;
