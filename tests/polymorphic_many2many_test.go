package tests_test

import (
	"testing"
)

// DB Tables structure:
//
//	poly_tags
//	    id - integer
//	    name - string
//
//	poly_posts
//	    id - integer
//	    name - string
//
//	poly_videos
//	    id - integer
//	    name - string
//
//	taggables
//	    poly_tag_id   - integer
//	    taggable_id   - integer
//	    taggable_type - string
type PolyTag struct {
	ID   int `gorm:"primary_key"`
	Name string
}

type PolyPost struct {
	ID   int `gorm:"primary_key"`
	Name string
	Tags []*PolyTag `gorm:"many2many:taggables;polymorphic:Taggable"`
}

type PolyVideo struct {
	ID   int `gorm:"primary_key"`
	Name string
	Tags []*PolyTag `gorm:"many2many:taggables;polymorphic:Taggable;polymorphicValue:video"`
}

func setupPolymorphicMany2Many(t *testing.T) {
	DB.Migrator().DropTable("taggables")
	DB.Migrator().DropTable(&PolyTag{}, &PolyPost{}, &PolyVideo{})

	if err := DB.AutoMigrate(&PolyTag{}, &PolyPost{}, &PolyVideo{}); err != nil {
		t.Fatalf("failed to AutoMigrate, got error %v", err)
	}
}

func TestPolymorphicMany2Many(t *testing.T) {
	setupPolymorphicMany2Many(t)

	tag1 := PolyTag{Name: "hero"}
	tag2 := PolyTag{Name: "bloods"}
	tag3 := PolyTag{Name: "frendship"}
	tag4 := PolyTag{Name: "romantic"}
	tag5 := PolyTag{Name: "gruesome"}

	// Test Save associations together
	post1 := PolyPost{Name: "First Post", Tags: []*PolyTag{&tag1, &tag2, &tag3}}
	if err := DB.Save(&post1).Error; err != nil {
		t.Fatalf("Data init fail : %v", err)
	}
	if count := DB.Model(&post1).Association("Tags").Count(); count != 3 {
		t.Errorf("Post1 should have 3 associations to tags, but got %d", count)
	}

	post2 := PolyPost{Name: "Second Post"}
	video1 := PolyVideo{Name: "First Video"}
	video2 := PolyVideo{Name: "Second Video"}
	DB.Save(&post2).Save(&video1).Save(&video2)

	// Test Append
	DB.Model(&post2).Association("Tags").Append(&tag2, &tag4)
	DB.Model(&video1).Association("Tags").Append(&tag1, &tag2, &tag5)
	DB.Model(&video2).Association("Tags").Append(&tag2, &tag3, &tag4)

	if count := DB.Model(&post2).Association("Tags").Count(); count != 2 {
		t.Errorf("Post2 should have 2 associations to tags, but got %d", count)
	}

	exists := false
	for _, tg := range post2.Tags {
		if exists = tg.Name == "bloods"; exists {
			break
		}
	}
	if !exists {
		t.Errorf("Post2 should have a tag named 'bloods'")
	}

	if count := DB.Model(&video1).Association("Tags").Count(); count != 3 {
		t.Errorf("Video1 should have 3 associations to tags, but got %d", count)
	}

	// cross-owner isolation: post1 must be unaffected by appends to post2/video1/video2
	if count := DB.Model(&post1).Association("Tags").Count(); count != 3 {
		t.Errorf("Post1 should still have 3 associations after other appends, but got %d", count)
	}

	// Test Replace
	tag6 := PolyTag{Name: "tag6"}
	DB.Model(&post2).Association("Tags").Replace(&tag5, &tag4, &tag6)
	tag2Exists, tag4Exists, tag5Exists, tag6Exists := false, false, false, false
	for _, tg := range post2.Tags {
		if !tag2Exists {
			tag2Exists = tg.Name == "bloods"
		}
		if !tag4Exists {
			tag4Exists = tg.Name == "romantic"
		}
		if !tag5Exists {
			tag5Exists = tg.Name == "gruesome"
		}
		if !tag6Exists {
			tag6Exists = tg.Name == "tag6"
		}
	}
	if tag2Exists {
		t.Errorf("Post2 should NOT HAVE a tag named 'bloods'")
	}
	if !tag4Exists {
		t.Errorf("Post2 should HAVE a tag named 'romantic'")
	}
	if !tag5Exists {
		t.Errorf("Post2 should HAVE a tag named 'gruesome'")
	}
	if !tag6Exists {
		t.Errorf("Post2 should HAVE a tag named 'tag6'")
	}

	// Test Delete (isolation: deleting tag1 from post1 must not touch post2/video1)
	DB.Model(&post1).Association("Tags").Delete(&tag1)
	if count := DB.Model(&post1).Association("Tags").Count(); count != 2 {
		t.Errorf("Post1 should be removed 1 association, should remain 2, but got %d", count)
	}
	if count := DB.Model(&post2).Association("Tags").Count(); count != 3 {
		t.Errorf("Post2 should be unaffected by post1 delete, should remain 3, but got %d", count)
	}
	if count := DB.Model(&video1).Association("Tags").Count(); count != 3 {
		t.Errorf("Video1 should be unaffected by post1 delete, should remain 3, but got %d", count)
	}

	// Test Clear
	if count := DB.Model(&video2).Association("Tags").Count(); count != 3 {
		t.Errorf("Video2 should have 3 association, but got %d", count)
	}
	DB.Model(&video2).Association("Tags").Clear()
	if count := DB.Model(&video2).Association("Tags").Count(); count != 0 {
		t.Errorf("Video2 should be removed all association, but got %d", count)
	}

	// join table must carry poly_tag_id + taggable_id + taggable_type and NO FK on taggable_id
	type taggableColumn struct {
		CID     int    `gorm:"column:cid"`
		Name    string `gorm:"column:name"`
		Type    string `gorm:"column:type"`
		Notnull int    `gorm:"column:notnull"`
		PK      int    `gorm:"column:pk"`
	}
	var cols []taggableColumn
	if err := DB.Raw("PRAGMA table_info(taggables)").Scan(&cols).Error; err != nil {
		t.Fatalf("failed to inspect taggables columns: %v", err)
	}
	hasTagID, hasTaggableID, hasTaggableType := false, false, false
	for _, c := range cols {
		switch c.Name {
		case "poly_tag_id":
			hasTagID = true
		case "taggable_id":
			hasTaggableID = true
		case "taggable_type":
			hasTaggableType = true
		}
	}
	if !hasTagID {
		t.Errorf("taggables should have poly_tag_id column")
	}
	if !hasTaggableID {
		t.Errorf("taggables should have taggable_id column")
	}
	if !hasTaggableType {
		t.Errorf("taggables should have taggable_type column")
	}

	// taggable_id is polymorphic (points to poly_posts OR poly_videos), so it must
	// NOT carry a foreign key back to either owner table.
	type fkRow struct {
		From string `gorm:"column:from"`
		To   string `gorm:"column:table"`
	}
	var fks []fkRow
	if err := DB.Raw("PRAGMA foreign_key_list(taggables)").Scan(&fks).Error; err != nil {
		t.Fatalf("failed to inspect taggables foreign keys: %v", err)
	}
	for _, fk := range fks {
		if fk.From == "taggable_id" {
			t.Errorf("taggables.taggable_id must NOT have a foreign key (it is polymorphic), but got FK to %q", fk.To)
		}
	}

	// The non-polymorphic side (poly_tag_id) must still carry a real FK to
	// poly_tags — confirms ParseConstraint suppresses only the owner FKs.
	tagFKExists := false
	for _, fk := range fks {
		if fk.From == "poly_tag_id" && fk.To == "poly_tags" {
			tagFKExists = true
		}
	}
	if !tagFKExists {
		t.Errorf("taggables.poly_tag_id should have a foreign key to poly_tags, got: %v", fks)
	}
}

func TestNamedPolymorphicMany2Many(t *testing.T) {
	setupPolymorphicMany2Many(t)

	tag1 := PolyTag{Name: "hero"}
	tag2 := PolyTag{Name: "bloods"}
	tag3 := PolyTag{Name: "frendship"}
	tag4 := PolyTag{Name: "romantic"}
	tag5 := PolyTag{Name: "gruesome"}

	// Video uses polymorphicValue:video, so its discriminator is "video" not "poly_videos"
	post1 := PolyPost{Name: "First Post", Tags: []*PolyTag{&tag1, &tag2, &tag3}}
	if err := DB.Save(&post1).Error; err != nil {
		t.Fatalf("Data init fail : %v", err)
	}
	if count := DB.Model(&post1).Association("Tags").Count(); count != 3 {
		t.Errorf("Post1 should have 3 associations to tags, but got %d", count)
	}

	post2 := PolyPost{Name: "Second Post"}
	video1 := PolyVideo{Name: "First Video"}
	video2 := PolyVideo{Name: "Second Video"}
	DB.Save(&post2).Save(&video1).Save(&video2)

	// Test Append
	DB.Model(&post2).Association("Tags").Append(&tag2, &tag4)
	DB.Model(&video1).Association("Tags").Append(&tag1, &tag2, &tag5)
	DB.Model(&video2).Association("Tags").Append(&tag2, &tag3, &tag4)

	if count := DB.Model(&video1).Association("Tags").Count(); count != 3 {
		t.Errorf("Video1 should have 3 associations to tags, but got %d", count)
	}

	exists := false
	for _, tg := range video1.Tags {
		if exists = tg.Name == "bloods"; exists {
			break
		}
	}
	if !exists {
		t.Errorf("Video1 should have a tag named 'bloods'")
	}

	// Test Replace
	tag6 := PolyTag{Name: "tag6"}
	DB.Model(&video1).Association("Tags").Replace(&tag2, &tag4, &tag6)
	tag2Exists, tag4Exists, tag5Exists, tag6Exists := false, false, false, false
	for _, tg := range video1.Tags {
		if !tag2Exists {
			tag2Exists = tg.Name == "bloods"
		}
		if !tag4Exists {
			tag4Exists = tg.Name == "romantic"
		}
		if !tag5Exists {
			tag5Exists = tg.Name == "gruesome"
		}
		if !tag6Exists {
			tag6Exists = tg.Name == "tag6"
		}
	}
	if !tag2Exists {
		t.Errorf("Video1 should HAVE a tag named 'bloods'")
	}
	if !tag4Exists {
		t.Errorf("Video1 should HAVE a tag named 'romantic'")
	}
	if tag5Exists {
		t.Errorf("Video1 should NOT HAVE a tag named 'gruesome'")
	}
	if !tag6Exists {
		t.Errorf("Video1 should HAVE a tag named 'tag6'")
	}

	// Test Delete
	DB.Model(&video1).Association("Tags").Delete(&tag2)
	if count := DB.Model(&video1).Association("Tags").Count(); count != 2 {
		t.Errorf("video1 should be removed 1 association, should remain 2, but got %d", count)
	}

	// post1 must be unaffected by video1's delete (different discriminator value)
	if count := DB.Model(&post1).Association("Tags").Count(); count != 3 {
		t.Errorf("Post1 should be unaffected by video1 delete, should remain 3, but got %d", count)
	}
}

// Composite-PK owner: the polymorphic ID column must mirror PrioritizedPrimaryField
// (the auto-increment ID), not PrimaryFields[0] (TenantID). Regression guard for
// the bug where tags leaked across owners sharing the same TenantID.
type PolyCompositePost struct {
	TenantID int `gorm:"primaryKey"`
	ID       int `gorm:"primaryKey;autoIncrement"`
	Name     string
	Tags     []*PolyTag `gorm:"many2many:composite_taggables;polymorphic:Taggable"`
}

func TestPolymorphicMany2ManyCompositePK(t *testing.T) {
	DB.Migrator().DropTable("composite_taggables")
	DB.Migrator().DropTable(&PolyTag{}, &PolyCompositePost{})

	if err := DB.AutoMigrate(&PolyTag{}, &PolyCompositePost{}); err != nil {
		t.Fatalf("failed to AutoMigrate, got error %v", err)
	}

	tag1 := PolyTag{Name: "a"}
	tag2 := PolyTag{Name: "b"}

	// Two posts in the SAME tenant (TenantID=1) but different IDs. If the
	// polymorphic ID mirrored TenantID, post1 and post2 would share tags.
	post1 := PolyCompositePost{TenantID: 1, Name: "p1", Tags: []*PolyTag{&tag1}}
	post2 := PolyCompositePost{TenantID: 1, Name: "p2", Tags: []*PolyTag{&tag2}}
	if err := DB.Save(&post1).Error; err != nil {
		t.Fatalf("save post1: %v", err)
	}
	if err := DB.Save(&post2).Error; err != nil {
		t.Fatalf("save post2: %v", err)
	}

	if count := DB.Model(&post1).Association("Tags").Count(); count != 1 {
		t.Errorf("post1 should have 1 tag, got %d (tags leaked across same-tenant posts?)", count)
	}
	if count := DB.Model(&post2).Association("Tags").Count(); count != 1 {
		t.Errorf("post2 should have 1 tag, got %d", count)
	}

	// Appending to post1 must not affect post2 (same TenantID, different ID).
	DB.Model(&post1).Association("Tags").Append(&tag2)
	if count := DB.Model(&post2).Association("Tags").Count(); count != 1 {
		t.Errorf("post2 should still have 1 tag after post1 append, got %d", count)
	}
}
