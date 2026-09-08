package service

import (
	"errors"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/CrowWizard/ailili-canvas/model"
	"github.com/CrowWizard/ailili-canvas/repository"
)

const maxAgentSkillContentRunes = 20000
const maxAgentSkillFileContentRunes = 20000

func ListSystemAgentSkills() ([]model.AgentSkill, error) {
	return repository.ListAgentSkills(model.AgentSkillSourceSystem, "", true)
}
func ListUserAgentSkills(userID string) ([]model.AgentSkill, error) {
	return repository.ListAgentSkills(model.AgentSkillSourceUser, strings.TrimSpace(userID), false)
}
func ListAdminAgentSkills() ([]model.AgentSkill, error) {
	return repository.ListAgentSkills(model.AgentSkillSourceSystem, "", false)
}

func GetSystemAgentSkillFile(skillID, filePath string) (model.AgentSkillFile, error) {
	filePath, err := normalizeAgentSkillPath(filePath)
	if err != nil {
		return model.AgentSkillFile{}, err
	}
	skill, ok, err := repository.GetAgentSkill(strings.TrimSpace(skillID))
	if err != nil {
		return model.AgentSkillFile{}, err
	}
	if !ok || skill.Source != model.AgentSkillSourceSystem || !skill.Enabled {
		return model.AgentSkillFile{}, errors.New("Skill 文件不可用")
	}
	file, ok, err := repository.GetAgentSkillFile(skill.ID, filePath)
	if err != nil {
		return model.AgentSkillFile{}, err
	}
	if !ok || file.Kind != "file" {
		return model.AgentSkillFile{}, errors.New("Skill 文件不存在")
	}
	return file, nil
}

func GetUserAgentSkillFile(userID, skillID, filePath string) (model.AgentSkillFile, error) {
	filePath, err := normalizeAgentSkillPath(filePath)
	if err != nil {
		return model.AgentSkillFile{}, err
	}
	skill, ok, err := repository.GetAgentSkill(strings.TrimSpace(skillID))
	if err != nil {
		return model.AgentSkillFile{}, err
	}
	if !ok || skill.Source != model.AgentSkillSourceUser || skill.OwnerUserID != strings.TrimSpace(userID) {
		return model.AgentSkillFile{}, errors.New("Skill 文件不存在")
	}
	file, ok, err := repository.GetAgentSkillFile(skill.ID, filePath)
	if err != nil {
		return model.AgentSkillFile{}, err
	}
	if !ok || file.Kind != "file" {
		return model.AgentSkillFile{}, errors.New("Skill 文件不存在")
	}
	return file, nil
}

func GetAdminAgentSkillFiles(skillID string) ([]model.AgentSkillFile, error) {
	skill, ok, err := repository.GetAgentSkill(strings.TrimSpace(skillID))
	if err != nil {
		return nil, err
	}
	if !ok || skill.Source != model.AgentSkillSourceSystem {
		return nil, errors.New("Skill 不存在")
	}
	return repository.ListAgentSkillFiles(skillID)
}

func SaveUserAgentSkill(userID string, item model.AgentSkill) (model.AgentSkill, error) {
	item.Source, item.OwnerUserID = model.AgentSkillSourceUser, strings.TrimSpace(userID)
	if item.ID != "" {
		existing, ok, err := repository.GetAgentSkill(item.ID)
		if err != nil {
			return item, err
		}
		if !ok || existing.Source != model.AgentSkillSourceUser || existing.OwnerUserID != item.OwnerUserID {
			return item, errors.New("Skill 不存在")
		}
	}
	return saveAgentSkill(item)
}

func SaveAdminAgentSkill(item model.AgentSkill) (model.AgentSkill, error) {
	item.Source, item.OwnerUserID = model.AgentSkillSourceSystem, ""
	if item.ID != "" {
		existing, ok, err := repository.GetAgentSkill(item.ID)
		if err != nil {
			return item, err
		}
		if !ok || existing.Source != model.AgentSkillSourceSystem {
			return item, errors.New("系统 Skill 不存在")
		}
	}
	return saveAgentSkill(item)
}

func DeleteUserAgentSkill(userID, id string) error {
	return deleteAgentSkill(model.AgentSkillSourceUser, userID, id)
}
func DeleteAdminAgentSkill(id string) error {
	return deleteAgentSkill(model.AgentSkillSourceSystem, "", id)
}

func saveAgentSkill(item model.AgentSkill) (model.AgentSkill, error) {
	item.ID, item.Name, item.Description = strings.TrimSpace(item.ID), strings.TrimSpace(item.Name), strings.TrimSpace(item.Description)
	if item.Name == "" || strings.TrimSpace(item.Content) == "" {
		return item, errors.New("Skill 名称和内容不能为空")
	}
	if utf8.RuneCountInString(item.Content) > maxAgentSkillContentRunes {
		return item, errors.New("Skill 内容不能超过 20000 个字符")
	}
	if item.ID == "" {
		item.ID, item.CreatedAt = newID("agent_skill"), time.Now().UTC().Format(time.RFC3339Nano)
	}
	if item.Source != model.AgentSkillSourceSystem && item.Source != model.AgentSkillSourceUser {
		return item, errors.New("Skill 来源无效")
	}
	item.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	files, err := normalizeAgentSkillFiles(item.ID, item.Files)
	if err != nil {
		return item, err
	}
	item.Files = files
	return repository.SaveAgentSkill(item, files)
}

func deleteAgentSkill(source model.AgentSkillSource, ownerUserID, id string) error {
	id = strings.TrimSpace(id)
	skill, ok, err := repository.GetAgentSkill(id)
	if err != nil {
		return err
	}
	if !ok || skill.Source != source || source == model.AgentSkillSourceUser && skill.OwnerUserID != strings.TrimSpace(ownerUserID) {
		return errors.New("Skill 不存在")
	}
	return repository.DeleteAgentSkill(id)
}

func normalizeAgentSkillFiles(skillID string, files []model.AgentSkillFile) ([]model.AgentSkillFile, error) {
	seen := make(map[string]bool, len(files))
	result := make([]model.AgentSkillFile, 0, len(files))
	for _, file := range files {
		file.Path = strings.TrimSpace(file.Path)
		if file.Path == "" || file.Path == "SKILL.md" || file.Kind != "file" && file.Kind != "folder" {
			return nil, errors.New("Skill 附属文件参数无效")
		}
		normalized, err := normalizeAgentSkillPath(file.Path)
		if err != nil || normalized != file.Path {
			return nil, errors.New("Skill 文件路径无效")
		}
		if seen[file.Path] {
			return nil, errors.New("Skill 文件路径不能重复")
		}
		seen[file.Path] = true
		if file.Kind == "folder" {
			if file.Content != "" {
				return nil, errors.New("Skill 目录不能包含内容")
			}
		} else if !utf8.ValidString(file.Content) || utf8.RuneCountInString(file.Content) > maxAgentSkillFileContentRunes {
			return nil, errors.New("Skill 附属文件内容无效")
		}
		file.SkillID, file.UpdatedAt = skillID, time.Now().UTC().Format(time.RFC3339Nano)
		if file.CreatedAt == "" {
			file.CreatedAt = file.UpdatedAt
		}
		result = append(result, file)
	}
	return result, nil
}

func normalizeAgentSkillPath(value string) (string, error) {
	if value == "" || strings.ContainsRune(value, 0) || strings.HasPrefix(value, "/") || strings.Contains(value, "\\") {
		return "", errors.New("Skill 文件路径无效")
	}
	cleaned := path.Clean(value)
	if cleaned == "." || cleaned != value || strings.HasPrefix(cleaned, "../") || strings.Contains(cleaned, ":") {
		return "", errors.New("Skill 文件路径无效")
	}
	return cleaned, nil
}
