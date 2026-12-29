-- name: ListPlants :many
SELECT p.id,p.name,p.variety,p.container_size,p.default_grow_days,p.space_units,p.created_at,p.updated_at,
COALESCE(h.ready::float8 / NULLIF(h.started,0), -1::float8)::float8 AS historical_yield,
COALESCE(round(h.weighted_days::numeric / NULLIF(h.started,0))::int, -1::int)::int AS average_grow_days,
COALESCE(a.active,0)::int AS active_batches,(p.image_data IS NOT NULL)::bool AS has_image,p.image_updated_at
FROM plants p
LEFT JOIN (SELECT plant_id,sum(started_quantity) started,sum(actual_ready_quantity) ready,sum((actual_ready_at-started_at)*started_quantity) weighted_days FROM production_batches WHERE status='completed' AND production_batches.nursery_id=$1 GROUP BY plant_id) h ON h.plant_id=p.id
LEFT JOIN (SELECT plant_id,count(*) active FROM production_batches WHERE status IN ('growing','ready') AND production_batches.nursery_id=$1 GROUP BY plant_id) a ON a.plant_id=p.id
WHERE p.nursery_id=$1 ORDER BY p.name,p.variety;

-- name: GetPlant :one
SELECT p.id,p.name,p.variety,p.container_size,p.default_grow_days,p.space_units,p.created_at,p.updated_at,
COALESCE(h.ready::float8 / NULLIF(h.started,0), -1::float8)::float8 AS historical_yield,
COALESCE(round(h.weighted_days::numeric / NULLIF(h.started,0))::int, -1::int)::int AS average_grow_days,
COALESCE(a.active,0)::int AS active_batches,(p.image_data IS NOT NULL)::bool AS has_image,p.image_updated_at
FROM plants p
LEFT JOIN (SELECT plant_id,sum(started_quantity) started,sum(actual_ready_quantity) ready,sum((actual_ready_at-started_at)*started_quantity) weighted_days FROM production_batches WHERE status='completed' AND production_batches.nursery_id=$2 GROUP BY plant_id) h ON h.plant_id=p.id
LEFT JOIN (SELECT plant_id,count(*) active FROM production_batches WHERE status IN ('growing','ready') AND production_batches.nursery_id=$2 GROUP BY plant_id) a ON a.plant_id=p.id
WHERE p.id=$1 AND p.nursery_id=$2;

-- name: CreatePlant :one
INSERT INTO plants(nursery_id,name,variety,container_size,default_grow_days,space_units) VALUES($1,$2,$3,$4,$5,$6) RETURNING id;
-- name: UpdatePlant :execrows
UPDATE plants SET name=$3,variety=$4,container_size=$5,default_grow_days=$6,space_units=$7,updated_at=now() WHERE id=$1 AND nursery_id=$2;
-- name: DeletePlant :execrows
DELETE FROM plants WHERE id=$1 AND nursery_id=$2;
-- name: SetPlantImage :execrows
UPDATE plants SET image_data=$3,image_content_type=$4,image_updated_at=now(),updated_at=now() WHERE id=$1 AND nursery_id=$2;
-- name: GetPlantImage :one
SELECT image_data,COALESCE(image_content_type,'')::text AS image_content_type FROM plants WHERE id=$1 AND nursery_id=$2 AND image_data IS NOT NULL;
-- name: DeletePlantImage :execrows
UPDATE plants SET image_data=NULL,image_content_type=NULL,image_updated_at=NULL,updated_at=now() WHERE id=$1 AND nursery_id=$2;
-- name: FindPlantID :one
SELECT id FROM plants WHERE nursery_id=$1 AND name=$2 AND variety=$3 AND container_size=$4 LIMIT 1;
