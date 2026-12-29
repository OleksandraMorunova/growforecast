package main

import (
	"context"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	account "growforecast/internal/modules/app/auth"
	"growforecast/internal/platform/config"
	query "growforecast/internal/platform/db"
)

func main() {
	ctx := context.Background()
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	db, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if cfg.Environment == "production" {
		log.Fatal("development seed is disabled in production")
	}
	hash, err := account.HashPassword("GrowForecastDemo123!")
	if err != nil {
		log.Fatal(err)
	}
	var userID, nurseryID int64
	err = db.QueryRow(ctx, `INSERT INTO users(name,email,password_hash) VALUES('Olivia Smith','demo@growforecast.local',$1) ON CONFLICT ((lower(email))) DO UPDATE SET name=EXCLUDED.name,password_hash=EXCLUDED.password_hash,updated_at=now() RETURNING id`, hash).Scan(&userID)
	if err != nil {
		log.Fatal(err)
	}
	err = db.QueryRow(ctx, `INSERT INTO nurseries(name,country,timezone,owner_user_id) VALUES('Green Valley Nursery','US','America/New_York',$1) ON CONFLICT(owner_user_id) DO UPDATE SET name=EXCLUDED.name RETURNING id`, userID).Scan(&nurseryID)
	if err != nil {
		log.Fatal(err)
	}
	_, err = db.Exec(ctx, `INSERT INTO subscriptions(nursery_id,plan,status) VALUES($1,'free','beta') ON CONFLICT(nursery_id) DO UPDATE SET plan='free',status='beta',updated_at=now()`, nurseryID)
	if err != nil {
		log.Fatal(err)
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer tx.Rollback(ctx)
	queries := query.New(tx)
	type demo struct {
		name, variety, container string
		days                     int
		space                    float64
	}
	plants := []demo{{"Hydrangea", "Limelight", "2L", 116, 2}, {"Lavender", "Hidcote", "1L", 91, 1}, {"Rose", "Bonica", "3L", 126, 3}}
	now := time.Now()
	for i, p := range plants {
		var id int64
		id, err = queries.FindPlantID(ctx, query.FindPlantIDParams{NurseryID: nurseryID, Name: p.name, Variety: p.variety, ContainerSize: p.container})
		if err == nil {
			continue
		}
		if err != pgx.ErrNoRows {
			log.Fatal(err)
		}
		id, err = queries.CreatePlant(ctx, query.CreatePlantParams{NurseryID: nurseryID, Name: p.name, Variety: p.variety, ContainerSize: p.container, DefaultGrowDays: int32(p.days), SpaceUnits: p.space})
		if err != nil {
			log.Fatal(err)
		}
		start := now.AddDate(0, 0, -p.days-30)
		ready := start.AddDate(0, 0, p.days+i*3)
		started := 500 + i*100
		actual := int(float64(started) * (0.81 + float64(i)*0.03))
		err = queries.CreateCompletedDemoBatch(ctx, query.CreateCompletedDemoBatchParams{NurseryID: nurseryID, PlantID: id, StartedQuantity: int32(started), CurrentQuantity: int32(actual), ExpectedYield: 0.85, StartedAt: start, ExpectedReadyAt: ready})
		if err != nil {
			log.Fatal(err)
		}
		for j, days := range []int{0, 14, 28, 56, 84} {
			qty := 100 + (i * 35) + (j * 45)
			status := "growing"
			if days == 0 {
				status = "ready"
			}
			startedAt := now.AddDate(0, 0, -p.days+days)
			readyAt := now.AddDate(0, 0, days)
			err = queries.CreateActiveDemoBatch(ctx, query.CreateActiveDemoBatchParams{NurseryID: nurseryID, PlantID: id, StartedQuantity: int32(qty), ExpectedYield: 0.84, StartedAt: startedAt, ExpectedReadyAt: readyAt, Status: status})
			if err != nil {
				log.Fatal(err)
			}
		}
	}
	_, err = tx.Exec(ctx, `WITH main AS (SELECT id FROM sites WHERE nursery_id=$1 AND is_main LIMIT 1)
		INSERT INTO growing_areas(site_id,name,type,capacity_units,sort_order)
		SELECT main.id,v.name,v.type,v.capacity,v.ord FROM main CROSS JOIN (VALUES
		('Greenhouse A','greenhouse',2000::numeric,1),('Greenhouse B','greenhouse',2500::numeric,2),('Propagation House','propagation_house',1200::numeric,3),('Field North','field',10000::numeric,4)) v(name,type,capacity,ord)
		ON CONFLICT(site_id,name) DO NOTHING`, nurseryID)
	if err != nil {
		log.Fatal(err)
	}
	_, err = tx.Exec(ctx, `WITH areas AS (SELECT id,row_number() OVER(ORDER BY sort_order) n FROM growing_areas WHERE site_id=(SELECT id FROM sites WHERE nursery_id=$1 AND is_main LIMIT 1)), batches AS (SELECT id,row_number() OVER(ORDER BY expected_ready_at,id) n FROM production_batches WHERE nursery_id=$1 AND status IN ('growing','ready')) UPDATE production_batches b SET growing_area_id=a.id FROM batches x JOIN areas a ON a.n=((x.n-1)%4)+1 WHERE b.id=x.id`, nurseryID)
	if err != nil {
		log.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		log.Fatal(err)
	}
	log.Println("demo account and data created: demo@growforecast.local / GrowForecastDemo123!")
}
