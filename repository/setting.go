package repository

import (
	"encoding/json"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// GetSettings reads public and private configuration from one database snapshot.
func GetSettings() (model.Settings, error) {
	db, err := DB()
	if err != nil {
		return model.Settings{}, err
	}
	return getSettings(db)
}

func getSettings(db *gorm.DB) (model.Settings, error) {
	// A single PostgreSQL statement gives every child table the same MVCC snapshot
	// without six sequential reads and a separate read-only transaction. Keep this
	// uncached so saves and writes made by another process are immediately visible.
	var snapshot struct{ Value []byte }
	if err := db.Raw(settingsSnapshotQuery, model.SettingKeyPrivate).Scan(&snapshot).Error; err != nil {
		return model.Settings{}, err
	}
	var settings model.Settings
	if err := json.Unmarshal(snapshot.Value, &settings); err != nil {
		return model.Settings{}, err
	}
	return settings, nil
}

const settingsSnapshotQuery = `
SELECT json_build_object(
    'private', COALESCE((SELECT value::json FROM settings WHERE key = ? LIMIT 1), '{}'::json),
    'public', json_build_object(
        'auth', json_build_object('allowRegister', config.allow_register),
        'storage', json_build_object(
            'mode', config.storage_mode,
            'allowUserProvider', config.allow_user_provider,
            'allowUserGlobalProvider', config.allow_user_global_provider,
            'videoReferenceInputMode', config.video_reference_input_mode
        ),
        'modelChannel', json_build_object(
            'defaultModel', config.default_model,
            'defaultImageModel', config.default_image_model,
            'defaultVideoModel', config.default_video_model,
            'defaultTextModel', config.default_text_model,
            'defaultAudioModel', config.default_audio_model,
            'systemPrompt', config.system_prompt,
            'allowCustomChannel', config.allow_custom_channel,
            'allowUserRemoteChannel', config.allow_user_remote_channel,
            'systemPrompts', json_build_object(
                'image', config.image_system_prompt,
                'video', config.video_system_prompt,
                'text', config.text_system_prompt,
                'workflow', config.workflow_system_prompt,
                'workflowAgent', config.workflow_agent_prompt
            ),
            'availableModels', COALESCE((
                SELECT json_agg(model ORDER BY position, model) FROM public_model_options
            ), '[]'::json),
            'modelCosts', COALESCE((
                SELECT json_agg(json_build_object(
                    'model', price.model, 'type', price.type, 'reserveCredits', price.reserve_credits,
                    'usageSource', COALESCE(price.usage_source, ''),
                    'text', CASE WHEN price.type = 'text' THEN json_build_object(
                        'inputCredits', price.input_credits, 'outputCredits', price.output_credits,
                        'cachedInputCredits', price.cached_input_credits
                    ) END,
                    'image', CASE WHEN price.type = 'image' THEN json_build_object(
                        'unit', COALESCE(price.image_unit, ''), 'rules', image.rules
                    ) END,
                    'video', CASE WHEN price.type = 'video' THEN json_build_object(
                        'unit', price.video_unit, 'tokenField', price.video_token_field, 'rules', video.rules
                    ) END,
                    'audio', CASE WHEN price.type = 'audio' THEN json_build_object('credits', price.audio_credits) END
                ) ORDER BY price.position, price.model)
                FROM model_prices price
                LEFT JOIN (
                    SELECT model, json_agg(json_build_object(
                        'size', size, 'quality', quality, 'credits', credits
                    ) ORDER BY position) AS rules
                    FROM image_price_tiers GROUP BY model
                ) image ON image.model = price.model
                LEFT JOIN (
                    SELECT model, json_agg(json_build_object(
                        'size', size, 'audio', audio, 'refVideo', ref_video, 'credits', credits
                    ) ORDER BY position) AS rules
                    FROM video_price_tiers GROUP BY model
                ) video ON video.model = price.model
            ), '[]'::json)
        )
    )
) AS value
FROM (SELECT 1) singleton
LEFT JOIN public_configs config ON config.id = 1
`

// SavePrivateSettings updates only the private configuration row.
func SavePrivateSettings(settings model.PrivateSetting, now string) (model.PrivateSetting, error) {
	db, err := DB()
	if err != nil {
		return settings, err
	}
	return settings, savePrivateSettings(db, settings, now)
}

func savePrivateSettings(db *gorm.DB, settings model.PrivateSetting, now string) error {
	value, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	item := model.Setting{Key: model.SettingKeyPrivate, Value: value, CreatedAt: now, UpdatedAt: now}
	return db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "key"}}, DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at"})}).Create(&item).Error
}
