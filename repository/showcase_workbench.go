package repository

import (
    "encoding/json"
    "errors"

    "github.com/CrowWizard/canvas/model"
    "gorm.io/gorm"
    "gorm.io/gorm/clause"
)

// 历史、文件引用和购买归属均由外层购买事务提交。
func insertShowcaseWorkbenchClone(tx *gorm.DB, clone model.ShowcaseClone, kind, at string,
    payload json.RawMessage, objects []model.StorageObject, jobs []model.StorageThumbnailJob) error {
    if !json.Valid(payload) || clone.LogID == "" { return errors.New("invalid showcase history") }
    if len(objects) > 0 {
        if err := tx.Create(&objects).Error; err != nil { return err }
    }
    if len(jobs) > 0 {
        if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&jobs).Error; err != nil { return err }
    }
    refType := model.StorageRefImageLog
    if kind == "image" {
        log := model.ImageGenerationLog{ID: clone.LogID, UserID: clone.UserID, Status: "成功",
            PayloadJSON: string(payload), CreatedAt: at, UpdatedAt: at}
        if err := tx.Create(&log).Error; err != nil { return err }
    } else {
        refType = model.StorageRefVideoLog
        log := model.VideoGenerationLog{ID: clone.LogID, UserID: clone.UserID, Status: "成功",
            VideoID: clone.LogID, PayloadJSON: string(payload), CreatedAt: at, UpdatedAt: at}
        if err := tx.Create(&log).Error; err != nil { return err }
    }
    refs := make([]model.StorageObjectRef, 0, len(objects))
    for _, object := range objects {
        refs = append(refs, model.StorageObjectRef{ObjectID: object.ID, RefType: refType,
            RefID: clone.LogID, UserID: clone.UserID})
    }
    if len(refs) == 0 { return nil }
    return tx.Create(&refs).Error
}

func GetShowcaseCloneLog(userID, id, kind string) (json.RawMessage, error) {
    db, err := DB()
    if err != nil { return nil, err }
    query := db.Where("user_id = ? AND id = ? AND deleted_at = ?", userID, id, "")
    var raw string
    if kind == "image" {
        var log model.ImageGenerationLog
        err = query.First(&log).Error
        raw = log.PayloadJSON
    } else if kind == "video" {
        var log model.VideoGenerationLog
        err = query.First(&log).Error
        raw = log.PayloadJSON
    } else { return nil, errors.New("invalid showcase history type") }
    if errors.Is(err, gorm.ErrRecordNotFound) { return nil, nil }
    return json.RawMessage(raw), err
}
