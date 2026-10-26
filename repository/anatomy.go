package repository

import (
	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
)

func GetAnatomyGenerationCheckpoint(userID, id string) (model.AnatomyGenerationCheckpoint, error) {
	db, err := DB()
	if err != nil { return model.AnatomyGenerationCheckpoint{}, err }
	var checkpoint model.AnatomyGenerationCheckpoint
	err = db.Where("user_id = ? AND id = ?", userID, id).Take(&checkpoint).Error
	return checkpoint, err
}

func SaveAnatomyGenerationCheckpoint(checkpoint model.AnatomyGenerationCheckpoint) error {
	db, err := DB()
	if err != nil { return err }
	return db.Save(&checkpoint).Error
}

func ListAnatomyProjects(userID string) ([]model.AnatomyProject, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	projects := []model.AnatomyProject{}
	err = db.Select("id", "title", "example", "created_at", "updated_at").Where("user_id = ?", userID).Order("updated_at DESC").Find(&projects).Error
	return projects, err
}
func GetAnatomyProject(userID, id string) (model.AnatomyProject, error) {
	db, err := DB()
	if err != nil {
		return model.AnatomyProject{}, err
	}
	var project model.AnatomyProject
	err = db.Where("user_id = ? AND id = ?", userID, id).Take(&project).Error
	return project, err
}
func CreateAnatomyProject(project model.AnatomyProject) (model.AnatomyProject, error) {
	db, err := DB()
	if err != nil {
		return model.AnatomyProject{}, err
	}
	err = db.Create(&project).Error
	return project, err
}
func UpdateAnatomyProject(project model.AnatomyProject) (model.AnatomyProject, error) {
	db, err := DB()
	if err != nil {
		return model.AnatomyProject{}, err
	}
	result := db.Model(&model.AnatomyProject{}).Where("user_id = ? AND id = ?", project.UserID, project.ID).Select("title", "prompt", "svg", "html", "report", "example", "updated_at").Updates(&project)
	if result.Error != nil {
		return model.AnatomyProject{}, result.Error
	}
	if result.RowsAffected == 0 {
		return model.AnatomyProject{}, gorm.ErrRecordNotFound
	}
	return project, nil
}
