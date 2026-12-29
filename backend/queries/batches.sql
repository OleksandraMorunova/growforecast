-- name: ListBatches :many
SELECT b.id,b.plant_id,(concat_ws(' ',p.name,nullif(p.variety,''))||' / '||p.container_size)::text AS plant_name,b.started_quantity,b.current_quantity,b.expected_yield,floor(b.current_quantity*b.expected_yield)::int AS expected_quantity,b.started_at,b.expected_ready_at,b.actual_ready_at,b.actual_ready_quantity,b.status,b.notes,b.created_at,b.updated_at FROM production_batches b JOIN plants p ON p.id=b.plant_id AND p.nursery_id=b.nursery_id WHERE b.nursery_id=$1 ORDER BY b.expected_ready_at,b.id;
-- name: ListBatchesByStatus :many
SELECT b.id,b.plant_id,(concat_ws(' ',p.name,nullif(p.variety,''))||' / '||p.container_size)::text AS plant_name,b.started_quantity,b.current_quantity,b.expected_yield,floor(b.current_quantity*b.expected_yield)::int AS expected_quantity,b.started_at,b.expected_ready_at,b.actual_ready_at,b.actual_ready_quantity,b.status,b.notes,b.created_at,b.updated_at FROM production_batches b JOIN plants p ON p.id=b.plant_id AND p.nursery_id=b.nursery_id WHERE b.nursery_id=$1 AND b.status=$2 ORDER BY b.expected_ready_at,b.id;
-- name: GetBatch :one
SELECT b.id,b.plant_id,(concat_ws(' ',p.name,nullif(p.variety,''))||' / '||p.container_size)::text AS plant_name,b.started_quantity,b.current_quantity,b.expected_yield,floor(b.current_quantity*b.expected_yield)::int AS expected_quantity,b.started_at,b.expected_ready_at,b.actual_ready_at,b.actual_ready_quantity,b.status,b.notes,b.created_at,b.updated_at FROM production_batches b JOIN plants p ON p.id=b.plant_id AND p.nursery_id=b.nursery_id WHERE b.id=$1 AND b.nursery_id=$2;
-- name: CreateBatch :one
INSERT INTO production_batches(nursery_id,plant_id,started_quantity,current_quantity,expected_yield,started_at,expected_ready_at,status,notes)
SELECT $1,p.id,$3,$4,$5,$6,$7,$8,$9 FROM plants p WHERE p.id=$2 AND p.nursery_id=$1 RETURNING id;
-- name: UpdateBatch :execrows
UPDATE production_batches b SET plant_id=$3,started_quantity=$4,current_quantity=$5,expected_yield=$6,started_at=$7,expected_ready_at=$8,status=$9,notes=$10,updated_at=now() WHERE b.id=$1 AND b.nursery_id=$2 AND b.status NOT IN ('completed','cancelled') AND EXISTS (SELECT 1 FROM plants p WHERE p.id=$3 AND p.nursery_id=$2);
-- name: DeleteBatch :execrows
DELETE FROM production_batches WHERE id=$1 AND nursery_id=$2;
-- name: CompleteBatch :execrows
UPDATE production_batches SET current_quantity=$3,actual_ready_quantity=$3,actual_ready_at=$4,status='completed',updated_at=now() WHERE id=$1 AND nursery_id=$2 AND status IN ('growing','ready') AND $4>=started_at;
-- name: CancelBatch :execrows
UPDATE production_batches SET status='cancelled',updated_at=now() WHERE id=$1 AND nursery_id=$2 AND status IN ('growing','ready');
-- name: CreateCompletedDemoBatch :exec
INSERT INTO production_batches(nursery_id,plant_id,started_quantity,current_quantity,expected_yield,started_at,expected_ready_at,actual_ready_at,actual_ready_quantity,status,notes) VALUES($1,$2,$3,$4,$5,$6,$7,$7,$4,'completed','Historical demo batch');
-- name: CreateActiveDemoBatch :exec
INSERT INTO production_batches(nursery_id,plant_id,started_quantity,current_quantity,expected_yield,started_at,expected_ready_at,status,notes) VALUES($1,$2,$3,$3,$4,$5,$6,$7,'Demo production');
