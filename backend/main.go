package main

import (
	"archive/zip"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// GORM Models
type Advertiser struct {
	ID   uint   `gorm:"primaryKey" json:"id"`
	Name string `gorm:"not null" json:"name"`
}

type Building struct {
	ID   string  `gorm:"primaryKey" json:"id"`
	Name string  `gorm:"not null" json:"name"`
	Lat  float64 `json:"lat"`
	Lng  float64 `json:"lng"`
}

type Screen struct {
	ID         string   `gorm:"primaryKey" json:"id"`
	BuildingID string   `json:"building_id"`
	Building   Building `gorm:"foreignKey:BuildingID" json:"building"`
	QRCode     string   `gorm:"unique;not null" json:"qr_code"`
}

type Operator struct {
	ID       string `gorm:"primaryKey" json:"id"`
	Name     string `gorm:"not null" json:"name"`
	GridZone string `json:"grid_zone"`
}

type Campaign struct {
	ID           uint        `gorm:"primaryKey" json:"id"`
	Name         string      `gorm:"not null" json:"name"`
	AdvertiserID *uint       `json:"advertiser_id"`
	Advertiser   *Advertiser `gorm:"foreignKey:AdvertiserID" json:"advertiser"`
	StartDate    string      `gorm:"not null" json:"start_date"`
	EndDate      string      `gorm:"not null" json:"end_date"`
	Status       string      `gorm:"default:active" json:"status"`
	CreatedAt    time.Time   `json:"created_at"`

	// Virtual fields for summary
	TotalTasks     int64  `gorm:"-" json:"total_tasks"`
	ApprovedTasks  int64  `gorm:"-" json:"approved_tasks"`
	AdvertiserName string `gorm:"-" json:"advertiser_name"`
}

type CampaignScreen struct {
	ID            uint      `gorm:"primaryKey"`
	CampaignID    uint      `gorm:"uniqueIndex:idx_camp_screen" json:"campaign_id"`
	ScreenID      string    `gorm:"uniqueIndex:idx_camp_screen" json:"screen_id"`
	Status        string    `gorm:"default:not_started" json:"status"`
	ExpectedCount int       `gorm:"default:1" json:"expected_count"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type Assignment struct {
	ID         uint      `gorm:"primaryKey"`
	CampaignID uint      `gorm:"uniqueIndex:idx_assignment" json:"campaign_id"`
	ScreenID   string    `gorm:"uniqueIndex:idx_assignment" json:"screen_id"`
	OperatorID string    `gorm:"uniqueIndex:idx_assignment" json:"operator_id"`
	DueAt      string    `json:"due_at"`
	RouteOrder int       `gorm:"default:0" json:"route_order"`
	Status     string    `gorm:"default:assigned" json:"status"`
	CreatedAt  time.Time `json:"created_at"`
}

type Photo struct {
	ID           uint       `gorm:"primaryKey" json:"id"`
	ScreenID     string     `json:"screen_id"`
	OperatorID   string     `json:"operator_id"`
	AdvertiserID *uint      `json:"advertiser_id"`
	CampaignID   *uint      `json:"campaign_id"`
	URL          string     `gorm:"not null" json:"url"`
	Timestamp    time.Time  `gorm:"not null" json:"timestamp"`
	Lat          float64    `json:"lat"`
	Lng          float64    `json:"lng"`
	Status       string     `gorm:"default:pending" json:"status"`
	ReviewNote   string     `json:"review_note"`
	ReviewedAt   *time.Time `json:"reviewed_at"`
	ExportedAt   *time.Time `json:"exported_at"`

	// Virtual fields
	BuildingName   string `gorm:"-" json:"building_name"`
	OperatorName   string `gorm:"-" json:"operator_name"`
	AdvertiserName string `gorm:"-" json:"advertiser_name"`
	QRCode         string `gorm:"-" json:"qr_code"`
}

type ExportBatch struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	PhotoCount   int       `json:"photo_count"`
	SuccessCount int       `json:"success_count"`
	CreatedAt    time.Time `json:"created_at"`
	Note         string    `json:"note"`
	ManifestPath string    `json:"manifest_path"`
}

type AppSetting struct {
	Key   string `gorm:"primaryKey"`
	Value string
}

var DB *gorm.DB

func initDB() {
	dsn := "host=localhost user=postgres password=password dbname=tmnpop port=5432 sslmode=disable TimeZone=Asia/Jakarta"
	if os.Getenv("DATABASE_URL") != "" {
		dsn = os.Getenv("DATABASE_URL")
	}

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatal("Failed to connect to database:", err)
	}

	DB = db
	log.Println("Database connection established")
}

func main() {
	initDB()

	r := gin.Default()

	// CORS
	r.Use(func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "POST, GET, OPTIONS, PUT, DELETE")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization")
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}
		c.Next()
	})

	r.Static("/uploads", "./uploads")

	// --- CAMPAIGNS ---
	r.GET("/api/campaigns", func(c *gin.Context) {
		var campaigns []Campaign
		DB.Preload("Advertiser").Order("id DESC").Find(&campaigns)

		for i := range campaigns {
			DB.Model(&CampaignScreen{}).Where("campaign_id = ?", campaigns[i].ID).Count(&campaigns[i].TotalTasks)
			DB.Model(&CampaignScreen{}).Where("campaign_id = ? AND status = 'approved'", campaigns[i].ID).Count(&campaigns[i].ApprovedTasks)
			if campaigns[i].Advertiser != nil {
				campaigns[i].AdvertiserName = campaigns[i].Advertiser.Name
			}
		}
		c.JSON(http.StatusOK, campaigns)
	})

	r.POST("/api/campaigns", func(c *gin.Context) {
		var camp Campaign
		if err := c.ShouldBindJSON(&camp); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		camp.CreatedAt = time.Now()
		if err := DB.Create(&camp).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"success": true, "id": camp.ID})
	})

	r.POST("/api/campaigns/:id/generate-tasks", func(c *gin.Context) {
		campID := c.Param("id")
		var body struct {
			ScreenIDs []string `json:"screen_ids"`
		}
		c.ShouldBindJSON(&body)

		var screens []Screen
		query := DB
		if len(body.ScreenIDs) > 0 {
			query = query.Where("id IN ?", body.ScreenIDs)
		}
		query.Find(&screens)

		count := 0
		for _, s := range screens {
			cs := CampaignScreen{
				CampaignID: uint(castID(campID)),
				ScreenID:   s.ID,
				Status:     "not_started",
				UpdatedAt:  time.Now(),
			}
			DB.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "campaign_id"}, {Name: "screen_id"}},
				DoUpdates: clause.Assignments(map[string]interface{}{"status": "not_started", "updated_at": time.Now()}),
			}).Create(&cs)
			count++
		}
		c.JSON(http.StatusOK, gin.H{"success": true, "count": count})
	})

	r.GET("/api/campaigns/:id/tasks", func(c *gin.Context) {
		campID := c.Param("id")
		var results []struct {
			CampaignScreen
			QRCode                string     `json:"qr_code"`
			BuildingName          string     `json:"building_name"`
			Lat                   float64    `json:"lat"`
			Lng                   float64    `json:"lng"`
			OperatorID            string     `json:"operator_id"`
			OperatorName          string     `json:"operator_name"`
			DueAt                 string     `json:"due_at"`
			RouteOrder            int        `json:"route_order"`
			LatestPhotoID         uint       `json:"latest_photo_id"`
			LatestPhotoURL        string     `json:"latest_photo_url"`
			LatestPhotoTimestamp *time.Time `json:"latest_photo_timestamp"`
		}

		query := `
			SELECT cs.*, s.qr_code, b.name as building_name, b.lat, b.lng,
			       a.operator_id, o.name as operator_name, a.due_at, a.route_order,
			       p.id as latest_photo_id, p.url as latest_photo_url, p.timestamp as latest_photo_timestamp
			FROM campaign_screens cs
			JOIN screens s ON cs.screen_id = s.id
			JOIN buildings b ON s.building_id = b.id
			LEFT JOIN assignments a ON a.campaign_id = cs.campaign_id AND a.screen_id = cs.screen_id
			LEFT JOIN operators o ON a.operator_id = o.id
			LEFT JOIN LATERAL (
				SELECT id, url, timestamp FROM photos 
				WHERE photos.screen_id = cs.screen_id 
				ORDER BY timestamp DESC LIMIT 1
			) p ON true
			WHERE cs.campaign_id = ?
			ORDER BY a.route_order ASC, b.name ASC`

		DB.Raw(query, campID).Scan(&results)
		c.JSON(http.StatusOK, results)
	})

	// --- SITES ---
	r.GET("/api/sites", func(c *gin.Context) {
		var screens []Screen
		DB.Preload("Building").Find(&screens)
		
		var results []gin.H
		for _, s := range screens {
			results = append(results, gin.H{
				"id":            s.ID,
				"building_id":   s.BuildingID,
				"building_name": s.Building.Name,
				"lat":           s.Building.Lat,
				"lng":           s.Building.Lng,
				"qr_code":       s.QRCode,
			})
		}
		c.JSON(http.StatusOK, results)
	})

	r.POST("/api/sites/import", func(c *gin.Context) {
		var body struct {
			Sites []struct {
				BuildingID   string  `json:"building_id"`
				BuildingName string  `json:"building_name"`
				Lat          float64 `json:"lat"`
				Lng          float64 `json:"lng"`
				ScreenID     string  `json:"screen_id"`
				QRCode       string  `json:"qr_code"`
			} `json:"sites"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		imported := 0
		for _, item := range body.Sites {
			b := Building{ID: item.BuildingID, Name: item.BuildingName, Lat: item.Lat, Lng: item.Lng}
			DB.Clauses(clause.OnConflict{UpdateAll: true}).Create(&b)
			s := Screen{ID: item.ScreenID, BuildingID: item.BuildingID, QRCode: item.QRCode}
			DB.Clauses(clause.OnConflict{UpdateAll: true}).Create(&s)
			imported++
		}
		c.JSON(http.StatusOK, gin.H{"success": true, "imported": imported})
	})

	// --- ASSIGNMENTS ---
	r.POST("/api/assignments", func(c *gin.Context) {
		var body struct {
			CampaignID uint     `json:"campaign_id"`
			ScreenIDs  []string `json:"screen_ids"`
			OperatorID string   `json:"operator_id"`
			DueAt      string   `json:"due_at"`
		}
		c.ShouldBindJSON(&body)

		count := 0
		for i, sID := range body.ScreenIDs {
			as := Assignment{
				CampaignID: body.CampaignID,
				ScreenID:   sID,
				OperatorID: body.OperatorID,
				DueAt:      body.DueAt,
				RouteOrder: i + 1,
				CreatedAt:  time.Now(),
			}
			DB.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "campaign_id"}, {Name: "screen_id"}, {Name: "operator_id"}},
				DoUpdates: clause.Assignments(map[string]interface{}{"due_at": body.DueAt, "route_order": i + 1}),
			}).Create(&as)
			count++
		}
		c.JSON(http.StatusOK, gin.H{"success": true, "count": count})
	})

	// --- PHOTOS & UPLOAD ---
	r.POST("/api/upload", func(c *gin.Context) {
		file, _ := c.FormFile("photo")
		screenID := c.PostForm("screen_id")
		operatorID := c.PostForm("operator_id")
		lat, _ := strconv.ParseFloat(c.PostForm("lat"), 64)
		lng, _ := strconv.ParseFloat(c.PostForm("lng"), 64)
		timestamp, _ := time.Parse(time.RFC3339, c.PostForm("timestamp"))

		filename := fmt.Sprintf("%d-%s", time.Now().UnixNano(), file.Filename)
		savePath := filepath.Join("./uploads", filename)
		c.SaveUploadedFile(file, savePath)

		url := "/uploads/" + filename
		photo := Photo{
			ScreenID:   screenID,
			OperatorID: operatorID,
			URL:        url,
			Timestamp:  timestamp,
			Lat:        lat,
			Lng:        lng,
			Status:     "pending",
		}

		// Try to find advertiser and campaign automatically
		var camp Campaign
		DB.Where("status = 'active'").Order("id DESC").First(&camp)
		if camp.ID > 0 {
			photo.CampaignID = &camp.ID
			photo.AdvertiserID = camp.AdvertiserID
		}

		DB.Create(&photo)
		
		// Update Campaign Screen status to under_review
		DB.Model(&CampaignScreen{}).Where("campaign_id = ? AND screen_id = ?", camp.ID, screenID).Update("status", "under_review")

		c.JSON(http.StatusOK, photo)
	})

	r.GET("/api/dashboard/photos", func(c *gin.Context) {
		var photos []Photo
		// In production, use complex joins. Simplified here.
		DB.Order("timestamp DESC").Find(&photos)
		
		var results []gin.H
		for _, p := range photos {
			var bName, opName, advName, qr string
			DB.Table("buildings").Select("buildings.name").Joins("JOIN screens ON screens.building_id = buildings.id").Where("screens.id = ?", p.ScreenID).Scan(&bName)
			DB.Table("operators").Select("name").Where("id = ?", p.OperatorID).Scan(&opName)
			if p.AdvertiserID != nil {
				DB.Table("advertisers").Select("name").Where("id = ?", *p.AdvertiserID).Scan(&advName)
			}
			DB.Table("screens").Select("qr_code").Where("id = ?", p.ScreenID).Scan(&qr)

			results = append(results, gin.H{
				"id":              p.ID,
				"url":             p.URL,
				"timestamp":       p.Timestamp,
				"status":          p.Status,
				"review_note":     p.ReviewNote,
				"screen_id":       p.ScreenID,
				"building_name":   bName,
				"operator_name":   opName,
				"advertiser_name": advName,
				"advertiser_id":   p.AdvertiserID,
				"qr_code":         qr,
				"lat":             p.Lat,
				"lng":             p.Lng,
			})
		}
		c.JSON(http.StatusOK, results)
	})

	r.POST("/api/photos/update-status", func(c *gin.Context) {
		var body struct {
			PhotoID    uint   `json:"photo_id"`
			Status     string `json:"status"`
			ReviewNote string `json:"review_note"`
		}
		c.ShouldBindJSON(&body)
		
		now := time.Now()
		DB.Model(&Photo{}).Where("id = ?", body.PhotoID).Updates(map[string]interface{}{
			"status":      body.Status,
			"review_note": body.ReviewNote,
			"reviewed_at": &now,
		})

		var photo Photo
		DB.First(&photo, body.PhotoID)
		if photo.CampaignID != nil {
			DB.Model(&CampaignScreen{}).Where("campaign_id = ? AND screen_id = ?", *photo.CampaignID, photo.ScreenID).Update("status", body.Status)
		}
		c.JSON(http.StatusOK, gin.H{"success": true})
	})

	r.POST("/api/photos/retask", func(c *gin.Context) {
		var body struct {
			PhotoID uint   `json:"photo_id"`
			Note    string `json:"note"`
		}
		c.ShouldBindJSON(&body)

		var photo Photo
		DB.First(&photo, body.PhotoID)
		
		DB.Model(&photo).Updates(map[string]interface{}{"status": "rejected", "review_note": body.Note})
		
		var activeCamp Campaign
		DB.Where("status = 'active'").Order("id DESC").First(&activeCamp)
		
		if activeCamp.ID > 0 {
			cs := CampaignScreen{CampaignID: activeCamp.ID, ScreenID: photo.ScreenID, Status: "not_started", UpdatedAt: time.Now()}
			DB.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "campaign_id"}, {Name: "screen_id"}},
				DoUpdates: clause.Assignments(map[string]interface{}{"status": "not_started", "updated_at": time.Now()}),
			}).Create(&cs)
		}
		c.JSON(http.StatusOK, gin.H{"success": true})
	})

	// --- MOBILE & ANALYTICS ---
	r.GET("/api/tasks/pending", func(c *gin.Context) {
		opID := c.Query("operator_id")
		var results []struct {
			CampaignID     uint   `json:"campaign_id"`
			ScreenID       string `json:"screen_id"`
			TaskStatus     string `json:"task_status"`
			QRCode         string `json:"qr_code"`
			BuildingName   string `json:"building_name"`
			DueAt          string `json:"due_at"`
			RouteOrder     int    `json:"route_order"`
			CampaignName   string `json:"campaign_name"`
			AdvertiserName string `json:"advertiser_name"`
		}

		query := `
			SELECT cs.campaign_id, cs.screen_id, cs.status as task_status,
			       s.qr_code, b.name as building_name, a.due_at, a.route_order,
			       c.name as campaign_name, ad.name as advertiser_name
			FROM campaign_screens cs
			JOIN campaigns c ON cs.campaign_id = c.id
			LEFT JOIN advertisers ad ON c.advertiser_id = ad.id
			JOIN screens s ON cs.screen_id = s.id
			JOIN buildings b ON s.building_id = b.id
			LEFT JOIN assignments a ON cs.campaign_id = a.campaign_id AND cs.screen_id = a.screen_id
			WHERE cs.status IN ('not_started', 'rejected')
			  AND (a.operator_id = ? OR a.operator_id IS NULL)
			  AND c.status = 'active'
			ORDER BY a.route_order ASC, b.name ASC`

		DB.Raw(query, opID).Scan(&results)
		c.JSON(http.StatusOK, results)
	})

	r.GET("/api/analytics/progress", func(c *gin.Context) {
		var results []struct {
			ID             uint   `json:"id"`
			Name           string `json:"name"`
			AdvertiserID   uint   `json:"advertiser_id"`
			AdvertiserName string `json:"advertiser_name"`
			TotalTasks     int64  `json:"total_tasks"`
			ApprovedTasks  int64  `json:"approved_tasks"`
		}

		query := `
			SELECT c.id, c.name, c.advertiser_id, a.name as advertiser_name,
			       COUNT(cs.id) as total_tasks,
			       SUM(CASE WHEN cs.status IN ('approved', 'exported') THEN 1 ELSE 0 END) as approved_tasks
			FROM campaigns c
			LEFT JOIN advertisers a ON c.advertiser_id = a.id
			LEFT JOIN campaign_screens cs ON c.id = cs.campaign_id
			WHERE c.status = 'active'
			GROUP BY c.id, c.name, c.advertiser_id, a.name`

		DB.Raw(query).Scan(&results)
		c.JSON(http.StatusOK, results)
	})

	r.GET("/api/analytics/buildings", func(c *gin.Context) {
		var results []struct {
			CampaignID      uint    `json:"campaign_id"`
			CampaignName    string  `json:"campaign_name"`
			BuildingID      string  `json:"building_id"`
			BuildingName    string  `json:"building_name"`
			TotalScreens    int64   `json:"total_screens"`
			ApprovedScreens int64   `json:"approved_screens"`
			MissingScreens  int64   `json:"missing_screens"`
		}
		query := `
			SELECT c.id as campaign_id, c.name as campaign_name,
			       b.id as building_id, b.name as building_name,
			       COUNT(cs.id) as total_screens,
			       SUM(CASE WHEN cs.status IN ('approved', 'exported') THEN 1 ELSE 0 END) as approved_screens,
			       SUM(CASE WHEN cs.status = 'not_started' THEN 1 ELSE 0 END) as missing_screens
			FROM campaign_screens cs
			JOIN campaigns c ON cs.campaign_id = c.id
			JOIN screens s ON cs.screen_id = s.id
			JOIN buildings b ON s.building_id = b.id
			WHERE c.status = 'active'
			GROUP BY c.id, b.id, c.name, b.name
			ORDER BY missing_screens DESC, b.name ASC`
		DB.Raw(query).Scan(&results)
		c.JSON(http.StatusOK, results)
	})

	r.GET("/api/analytics/operators", func(c *gin.Context) {
		var results []struct {
			ID             string `json:"id"`
			OperatorName   string `json:"operator_name"`
			TotalAssigned  int64  `json:"total_assigned"`
			CompletedTasks int64  `json:"completed_tasks"`
		}
		query := `
			SELECT o.id, o.name as operator_name,
			       COUNT(cs.id) as total_assigned,
			       SUM(CASE WHEN cs.status IN ('approved', 'exported') THEN 1 ELSE 0 END) as completed_tasks
			FROM assignments a
			JOIN campaign_screens cs ON a.campaign_id = cs.campaign_id AND a.screen_id = cs.screen_id
			JOIN operators o ON a.operator_id = o.id
			JOIN campaigns c ON cs.campaign_id = c.id
			WHERE c.status = 'active'
			GROUP BY o.id, o.name
			ORDER BY completed_tasks DESC`
		DB.Raw(query).Scan(&results)
		c.JSON(http.StatusOK, results)
	})

	// --- EXPORT ---
	r.POST("/api/export/zip", func(c *gin.Context) {
		var body struct {
			CampaignID   uint `json:"campaign_id"`
			AdvertiserID uint `json:"advertiser_id"`
		}
		c.ShouldBindJSON(&body)

		var camp Campaign
		DB.First(&camp, body.CampaignID)
		var adv Advertiser
		DB.First(&adv, body.AdvertiserID)

		safeAdv := regexp.MustCompile(`[^a-zA-Z0-9]`).ReplaceAllString(adv.Name, "_")
		safeCamp := regexp.MustCompile(`[^a-zA-Z0-9]`).ReplaceAllString(camp.Name, "_")
		zipName := fmt.Sprintf("%s_%s_%s.zip", safeAdv, safeCamp, strings.ReplaceAll(camp.StartDate, "-", ""))

		var photos []Photo
		DB.Where("advertiser_id = ? AND status IN ('approved', 'exported') AND timestamp BETWEEN ? AND ?", 
			body.AdvertiserID, camp.StartDate+" 00:00:00", camp.EndDate+" 23:59:59").Find(&photos)

		if len(photos) == 0 {
			c.JSON(http.StatusNotFound, gin.H{"error": "No approved photos found"})
			return
		}

		c.Header("Content-Disposition", "attachment; filename="+zipName)
		c.Header("Content-Type", "application/zip")
		
		zipWriter := zip.NewWriter(c.Writer)
		defer zipWriter.Close()

		for _, p := range photos {
			f, err := os.Open(filepath.Join(".", p.URL))
			if err != nil { continue }
			
			w, err := zipWriter.Create(filepath.Base(p.URL))
			if err != nil { f.Close(); continue }
			
			io.Copy(w, f)
			f.Close()
		}
	})

	// --- UTILS ---
	r.GET("/api/dashboard/stats", func(c *gin.Context) {
		var stats struct {
			TotalScreens    int64 `json:"total_screens"`
			CompletedPhotos int64 `json:"completed_photos"`
			PendingPhotos   int64 `json:"pending_photos"`
			ApprovedPhotos  int64 `json:"approved_photos"`
			RejectedPhotos  int64 `json:"rejected_photos"`
			FlaggedPhotos   int64 `json:"flagged_photos"`
			ExportedPhotos  int64 `json:"exported_photos"`
			ActiveOperators int64 `json:"active_operators"`
		}
		DB.Model(&Screen{}).Count(&stats.TotalScreens)
		DB.Model(&Photo{}).Count(&stats.CompletedPhotos)
		DB.Model(&Photo{}).Where("status = 'pending'").Count(&stats.PendingPhotos)
		DB.Model(&Photo{}).Where("status = 'approved'").Count(&stats.ApprovedPhotos)
		DB.Model(&Photo{}).Where("status = 'rejected'").Count(&stats.RejectedPhotos)
		DB.Model(&Photo{}).Where("status = 'flagged'").Count(&stats.FlaggedPhotos)
		DB.Model(&Photo{}).Where("status = 'exported'").Count(&stats.ExportedPhotos)
		DB.Model(&Photo{}).Select("count(distinct(operator_id))").Scan(&stats.ActiveOperators)
		
		c.JSON(http.StatusOK, stats)
	})

	// Start server
	port := os.Getenv("PORT")
	if port == "" { port = "8080" }
	r.Run(":" + port)
}

func castID(id string) uint {
	val, _ := strconv.Atoi(id)
	return uint(val)
}
func updateCampaignScreenStatus(screenID string, status string) {
	var activeCamp Campaign
	DB.Where("status = 'active'").Order("id DESC").First(&activeCamp)
	if activeCamp.ID > 0 {
		DB.Model(&CampaignScreen{}).Where("campaign_id = ? AND screen_id = ?", activeCamp.ID, screenID).Update("status", status)
	}
}
