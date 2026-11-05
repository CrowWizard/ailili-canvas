export type SeedAudioConfig = {
    referenceMode: "free" | "voice" | "audio" | "image";
    speaker: string;
    format: "mp3" | "wav" | "pcm" | "ogg_opus";
    sampleRate: number;
    speechRate: number;
    loudnessRate: number;
    pitchRate: number;
    enableSubtitle: boolean;
    aigcWatermark: boolean;
    metadataWatermark: boolean;
};

export const defaultSeedAudioConfig: SeedAudioConfig = { referenceMode: "free", speaker: "", format: "mp3", sampleRate: 0, speechRate: 0, loudnessRate: 0, pitchRate: 0, enableSubtitle: false, aigcWatermark: false, metadataWatermark: false };
export const seedAudioReferenceModeOptions = [{ value: "free", label: "自由生成" }, { value: "voice", label: "固定音色" }, { value: "audio", label: "音频参考" }, { value: "image", label: "图片参考" }] as const;
export const seedAudioFormatOptions = [{ value: "mp3", label: "MP3" }, { value: "wav", label: "WAV" }, { value: "ogg_opus", label: "OGG Opus" }, { value: "pcm", label: "PCM" }] as const;

// Official Doubao TTS 2.0 snapshot, retrieved 2026-11-04. Listing does not grant account access
// or promise the TTS catalogue's multilingual capabilities for Seed-Audio.
// https://docs.volcengine.com/docs/doubao-voice/tone-list-3?lang=zh
export const seedAudioVoiceOptions = [
    {
        "value": "zh_female_vv_uranus_bigtts",
        "label": "Vivi 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_female_xiaohe_uranus_bigtts",
        "label": "小何 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_male_m191_uranus_bigtts",
        "label": "云舟 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_male_taocheng_uranus_bigtts",
        "label": "小天 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_male_liufei_uranus_bigtts",
        "label": "刘飞 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_female_sophie_uranus_bigtts",
        "label": "魅力苏菲 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_female_qingxinnvsheng_uranus_bigtts",
        "label": "清新女声 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_female_cancan_uranus_bigtts",
        "label": "知性灿灿 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "zh_female_sajiaoxuemei_uranus_bigtts",
        "label": "撒娇学妹 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "zh_female_tianmeixiaoyuan_uranus_bigtts",
        "label": "甜美小源 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_female_tianmeitaozi_uranus_bigtts",
        "label": "甜美桃子 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_female_shuangkuaisisi_uranus_bigtts",
        "label": "爽快思思 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_female_peiqi_uranus_bigtts",
        "label": "佩奇猪 2.0 · 视频配音 · 中文",
        "category": "视频配音"
    },
    {
        "value": "zh_female_linjianvhai_uranus_bigtts",
        "label": "邻家女孩 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_male_shaonianzixin_uranus_bigtts",
        "label": "少年梓辛 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_male_sunwukong_uranus_bigtts",
        "label": "猴哥 2.0 · 视频配音 · 中文",
        "category": "视频配音"
    },
    {
        "value": "zh_female_yingyujiaoxue_uranus_bigtts",
        "label": "Tina老师 2.0 · 教育场景 · 中文",
        "category": "教育场景"
    },
    {
        "value": "zh_female_kefunvsheng_uranus_bigtts",
        "label": "暖阳女声 2.0 · 客服场景 · 中文",
        "category": "客服场景"
    },
    {
        "value": "zh_female_xiaoxue_uranus_bigtts",
        "label": "儿童绘本 2.0 · 有声阅读 · 中文",
        "category": "有声阅读"
    },
    {
        "value": "zh_male_dayi_uranus_bigtts",
        "label": "大壹 2.0 · 视频配音 · 中文",
        "category": "视频配音"
    },
    {
        "value": "zh_female_mizai_uranus_bigtts",
        "label": "黑猫侦探社咪仔 2.0 · 视频配音 · 中文",
        "category": "视频配音"
    },
    {
        "value": "zh_female_jitangnv_uranus_bigtts",
        "label": "鸡汤女 2.0 · 视频配音 · 中文",
        "category": "视频配音"
    },
    {
        "value": "zh_female_meilinvyou_uranus_bigtts",
        "label": "魅力女友 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_female_liuchangnv_uranus_bigtts",
        "label": "流畅女声 2.0 · 视频配音 · 中文",
        "category": "视频配音"
    },
    {
        "value": "zh_male_ruyayichen_uranus_bigtts",
        "label": "儒雅逸辰 2.0 · 视频配音 · 中文",
        "category": "视频配音"
    },
    {
        "value": "en_male_tim_uranus_bigtts",
        "label": "Tim · 外语音色 · 美式英语",
        "category": "外语音色"
    },
    {
        "value": "en_female_dacey_uranus_bigtts",
        "label": "Dacey · 外语音色 · 美式英语",
        "category": "外语音色"
    },
    {
        "value": "en_female_stokie_uranus_bigtts",
        "label": "Stokie · 外语音色 · 美式英语",
        "category": "外语音色"
    },
    {
        "value": "zh_female_wenroumama_uranus_bigtts",
        "label": "温柔妈妈 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_male_jieshuoxiaoming_uranus_bigtts",
        "label": "解说小明 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_female_tvbnv_uranus_bigtts",
        "label": "TVB女声 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_male_yizhipiannan_uranus_bigtts",
        "label": "译制片男 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_female_qiaopinv_uranus_bigtts",
        "label": "俏皮女声 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_female_zhishuaiyingzi_uranus_bigtts",
        "label": "直率英子 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "zh_male_linjiananhai_uranus_bigtts",
        "label": "邻家男孩 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_male_silang_uranus_bigtts",
        "label": "四郎 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "zh_male_ruyaqingnian_uranus_bigtts",
        "label": "儒雅青年 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_male_qingcang_uranus_bigtts",
        "label": "擎苍 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "zh_male_xionger_uranus_bigtts",
        "label": "熊二 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "zh_female_yingtaowanzi_uranus_bigtts",
        "label": "樱桃丸子 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "zh_male_wennuanahu_uranus_bigtts",
        "label": "温暖阿虎 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_male_naiqimengwa_uranus_bigtts",
        "label": "奶气萌娃 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_female_popo_uranus_bigtts",
        "label": "婆婆 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_female_gaolengyujie_uranus_bigtts",
        "label": "高冷御姐 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_male_aojiaobazong_uranus_bigtts",
        "label": "傲娇霸总 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_male_lanyinmianbao_uranus_bigtts",
        "label": "懒音绵宝 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "zh_male_fanjuanqingnian_uranus_bigtts",
        "label": "反卷青年 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_female_wenroushunv_uranus_bigtts",
        "label": "温柔淑女 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_female_gufengshaoyu_uranus_bigtts",
        "label": "古风少御 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "zh_male_huolixiaoge_uranus_bigtts",
        "label": "活力小哥 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_male_baqiqingshu_uranus_bigtts",
        "label": "霸气青叔 2.0 · 有声阅读 · 中文",
        "category": "有声阅读"
    },
    {
        "value": "zh_male_xuanyijieshuo_uranus_bigtts",
        "label": "悬疑解说 2.0 · 有声阅读 · 中文",
        "category": "有声阅读"
    },
    {
        "value": "zh_female_mengyatou_uranus_bigtts",
        "label": "萌丫头 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_female_tiexinnvsheng_uranus_bigtts",
        "label": "贴心女声 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_female_jitangmei_uranus_bigtts",
        "label": "鸡汤妹妹 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_male_cixingjieshuonan_uranus_bigtts",
        "label": "磁性解说男声 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_male_liangsangmengzai_uranus_bigtts",
        "label": "亮嗓萌仔 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_female_kailangjiejie_uranus_bigtts",
        "label": "开朗姐姐 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_male_gaolengchenwen_uranus_bigtts",
        "label": "高冷沉稳 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_male_shenyeboke_uranus_bigtts",
        "label": "深夜播客 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_male_lubanqihao_uranus_bigtts",
        "label": "鲁班七号 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "zh_female_jiaochuannv_uranus_bigtts",
        "label": "娇喘女声 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_female_linxiao_uranus_bigtts",
        "label": "林潇 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "zh_female_lingling_uranus_bigtts",
        "label": "玲玲姐姐 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "zh_female_chunribu_uranus_bigtts",
        "label": "春日部姐姐 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "zh_male_tangseng_uranus_bigtts",
        "label": "唐僧 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "zh_male_zhuangzhou_uranus_bigtts",
        "label": "庄周 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "zh_male_kailangdidi_uranus_bigtts",
        "label": "开朗弟弟 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_male_zhubajie_uranus_bigtts",
        "label": "猪八戒 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "zh_female_ganmaodianyin_uranus_bigtts",
        "label": "感冒电音姐姐 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "zh_female_chanmeinv_uranus_bigtts",
        "label": "谄媚女声 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_female_nvleishen_uranus_bigtts",
        "label": "女雷神 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "zh_female_qinqienv_uranus_bigtts",
        "label": "亲切女声 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_male_kuailexiaodong_uranus_bigtts",
        "label": "快乐小东 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_male_kailangxuezhang_uranus_bigtts",
        "label": "开朗学长 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_male_youyoujunzi_uranus_bigtts",
        "label": "悠悠君子 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_female_wenjingmaomao_uranus_bigtts",
        "label": "文静毛毛 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_female_zhixingnv_uranus_bigtts",
        "label": "知性女声 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_male_qingshuangnanda_uranus_bigtts",
        "label": "清爽男大 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_male_yuanboxiaoshu_uranus_bigtts",
        "label": "渊博小叔 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_male_yangguangqingnian_uranus_bigtts",
        "label": "阳光青年 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_female_qingchezizi_uranus_bigtts",
        "label": "清澈梓梓 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_female_tianmeiyueyue_uranus_bigtts",
        "label": "甜美悦悦 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_female_xinlingjitang_uranus_bigtts",
        "label": "心灵鸡汤 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_male_wenrouxiaoge_uranus_bigtts",
        "label": "温柔小哥 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_female_roumeinvyou_uranus_bigtts",
        "label": "柔美女友 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_male_dongfanghaoran_uranus_bigtts",
        "label": "东方浩然 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_female_wenrouxiaoya_uranus_bigtts",
        "label": "温柔小雅 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_male_tiancaitongsheng_uranus_bigtts",
        "label": "天才童声 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_female_wuzetian_uranus_bigtts",
        "label": "武则天 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "zh_female_gujie_uranus_bigtts",
        "label": "顾姐 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "zh_male_guanggaojieshuo_uranus_bigtts",
        "label": "广告解说 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "zh_female_shaoergushi_uranus_bigtts",
        "label": "少儿故事 2.0 · 有声阅读 · 中文",
        "category": "有声阅读"
    },
    {
        "value": "ICL_uranus_en_female_charlie_tob",
        "label": "Charlie 2.0 · 外语音色 · 美式英语",
        "category": "外语音色"
    },
    {
        "value": "ICL_uranus_en_male_ethan_tob",
        "label": "Ethan 2.0 · 外语音色 · 澳洲英语",
        "category": "外语音色"
    },
    {
        "value": "ICL_uranus_en_male_alastor_tob",
        "label": "Alastor 2.0 · 外语音色 · 英式英语",
        "category": "外语音色"
    },
    {
        "value": "ICL_uranus_en_male_chucky_tob",
        "label": "Chucky 2.0 · 外语音色 · 美式英语",
        "category": "外语音色"
    },
    {
        "value": "ICL_uranus_en_male_noah_tob",
        "label": "Noah 2.0 · 外语音色 · 美式英语",
        "category": "外语音色"
    },
    {
        "value": "ICL_uranus_en_male_jigsaw_tob",
        "label": "Jigsaw 2.0 · 外语音色 · 美式英语",
        "category": "外语音色"
    },
    {
        "value": "ICL_uranus_en_male_clown_man_tob",
        "label": "Clown Man 2.0 · 外语音色 · 美式英语",
        "category": "外语音色"
    },
    {
        "value": "ICL_uranus_en_male_cartoon_chef_tob",
        "label": "Cartoon Chef 2.0 · 外语音色 · 美式英语",
        "category": "外语音色"
    },
    {
        "value": "ICL_uranus_en_male_frosty_man_tob",
        "label": "Frosty Man 2.0 · 外语音色 · 美式英语",
        "category": "外语音色"
    },
    {
        "value": "ICL_uranus_en_male_the_grinch_tob",
        "label": "The Grinch 2.0 · 外语音色 · 美式英语",
        "category": "外语音色"
    },
    {
        "value": "ICL_uranus_en_male_kevin_mccallister_tob",
        "label": "Kevin McCallister 2.0 · 外语音色 · 美式英语",
        "category": "外语音色"
    },
    {
        "value": "ICL_uranus_en_male_michael_tob",
        "label": "Michael 2.0 · 外语音色 · 美式英语",
        "category": "外语音色"
    },
    {
        "value": "ICL_uranus_en_male_big_boogie_tob",
        "label": "Big Boogie 2.0 · 外语音色 · 美式英语",
        "category": "外语音色"
    },
    {
        "value": "ICL_uranus_en_male_xavier_tob",
        "label": "Xavier 2.0 · 外语音色 · 美式英语",
        "category": "外语音色"
    },
    {
        "value": "ICL_uranus_en_male_zayne_tob",
        "label": "Zayne 2.0 · 外语音色 · 美式英语",
        "category": "外语音色"
    },
    {
        "value": "ICL_uranus_zh_female_kefuwanjun_tob",
        "label": "客服婉君 2.0 · 客服场景 · 中文",
        "category": "客服场景"
    },
    {
        "value": "ICL_uranus_zh_female_yingxiaokefu_v2_tob",
        "label": "营销小楠 2.0 · 客服场景 · 中文",
        "category": "客服场景"
    },
    {
        "value": "ICL_uranus_zh_female_aojiaonvyou_tob",
        "label": "傲娇女友 2.0 · 角色扮演,S2S-SC · 中文",
        "category": "角色扮演"
    },
    {
        "value": "ICL_uranus_zh_female_aomanjiaosheng_tob",
        "label": "傲慢娇声 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "ICL_uranus_zh_female_xiemeinvwang_tob",
        "label": "邪魅女王 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "ICL_uranus_zh_female_bingjiaojiejie_tob",
        "label": "病娇姐姐 2.0 · 角色扮演,S2S-SC · 中文",
        "category": "角色扮演"
    },
    {
        "value": "ICL_uranus_zh_female_bingjiaomengmei_tob",
        "label": "病娇萌妹 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "ICL_uranus_zh_female_bingruoshaonv_tob",
        "label": "病弱少女 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "ICL_uranus_zh_female_chengshuwenrou_tob",
        "label": "成熟温柔 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "ICL_uranus_zh_female_chengshujiejie_tob",
        "label": "成熟姐姐 2.0 · 角色扮演,S2S-SC · 中文",
        "category": "角色扮演"
    },
    {
        "value": "ICL_uranus_zh_female_chunzhenshaonv_tob",
        "label": "纯真少女 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "ICL_uranus_zh_female_chunchenvsheng_tob",
        "label": "纯澈女生 2.0 · 通用场景 · 中文",
        "category": "通用场景"
    },
    {
        "value": "ICL_uranus_zh_female_wumeikeren_tob",
        "label": "妩媚可人 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "ICL_uranus_zh_female_guaiqiaokeer_tob",
        "label": "乖巧可儿 2.0 · 客服场景 · 中文",
        "category": "客服场景"
    },
    {
        "value": "ICL_uranus_zh_female_heainainai_tob",
        "label": "和蔼奶奶 2.0 · 视频配音 · 中文",
        "category": "视频配音"
    },
    {
        "value": "ICL_uranus_zh_female_huopodiaoman_tob",
        "label": "活泼刁蛮 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "ICL_uranus_zh_female_huoponvhai_tob",
        "label": "活泼女孩 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "ICL_uranus_zh_female_jiaohannvwang_tob",
        "label": "娇憨女王 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "ICL_uranus_zh_female_jiaoruoluoli_tob",
        "label": "娇弱萝莉 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "ICL_uranus_zh_female_jiaxiaozi_tob",
        "label": "假小子 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "ICL_uranus_zh_female_jinglingxiangdao_tob",
        "label": "精灵向导 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "ICL_uranus_zh_female_kailangtingting_tob",
        "label": "开朗婷婷 2.0 · 客服场景 · 中文",
        "category": "客服场景"
    },
    {
        "value": "ICL_uranus_zh_female_kefunvshengwenhecuishou_tob",
        "label": "外呼凌凌 2.0 · 客服场景 · 中文",
        "category": "客服场景"
    },
    {
        "value": "ICL_uranus_zh_female_kaixinxiaohong_tob",
        "label": "开心小鸿 2.0 · 客服场景 · 中文",
        "category": "客服场景"
    },
    {
        "value": "ICL_uranus_zh_female_keainvsheng_tob",
        "label": "可爱女生 2.0 · 角色扮演,S2S-SC · 中文",
        "category": "角色扮演"
    },
    {
        "value": "ICL_uranus_zh_female_lingdongxinxin_tob",
        "label": "灵动欣欣 2.0 · 客服场景 · 中文",
        "category": "客服场景"
    },
    {
        "value": "ICL_uranus_zh_female_linjuayi_tob",
        "label": "邻居阿姨 2.0 · 视频配音 · 中文",
        "category": "视频配音"
    },
    {
        "value": "ICL_uranus_zh_female_tianmeijiaoqiao_tob",
        "label": "甜美娇俏 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "ICL_uranus_zh_female_qinglenggaoya_tob",
        "label": "清冷高雅 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "ICL_uranus_zh_female_lixingyuanzi_tob",
        "label": "理性圆子 2.0 · 客服场景 · 中文",
        "category": "客服场景"
    },
    {
        "value": "ICL_uranus_zh_female_xingganmeihuo_tob",
        "label": "性感魅惑 2.0 · 角色扮演 · 中文",
        "category": "角色扮演"
    },
    {
        "value": "ICL_uranus_zh_female_nuanxinqianqian_tob",
        "label": "暖心茜茜 2.0 · 客服场景 · 中文",
        "category": "客服场景"
    },
    {
        "value": "ICL_uranus_zh_female_nuanxinxuejie_tob",
        "label": "暖心学姐 2.0 · 角色扮演,S2S-SC · 中文",
        "category": "角色扮演"
    }
];

export function isSeedAudioModel(model: string) { return model.trim() === "seed-audio-1.0"; }

export function resolveSeedAudioConfig(value?: Partial<SeedAudioConfig>): SeedAudioConfig {
    return { ...defaultSeedAudioConfig, ...value };
}

export function seedAudioSampleRates(format: SeedAudioConfig["format"]): number[] {
    if (format === "ogg_opus") return [48000];
    return [8000, 16000, 24000, 32000, ...(format === "mp3" ? [] : [40000]), 44100, 48000];
}

export function buildSeedAudioPrompt(prompt: string, instructions = "") {
    const detail = instructions.trim();
    return prompt + (detail ? "\n\n声音与演绎说明：\n" + detail : "");
}

export function validateSeedAudioConfig(config: SeedAudioConfig) {
    if (!seedAudioReferenceModeOptions.some((option) => option.value === config.referenceMode)) throw new Error("请选择有效的 Seed 参考方式");
    if (!seedAudioFormatOptions.some((option) => option.value === config.format)) throw new Error("Seed 音频仅支持 MP3、WAV、PCM 或 OGG Opus");
    if (config.sampleRate !== 0 && !seedAudioSampleRates(config.format).includes(config.sampleRate)) throw new Error("当前音频格式不支持所选采样率，请重新选择");
    for (const [label, value, min, max] of [["语速", config.speechRate, -50, 100], ["音量", config.loudnessRate, -50, 100], ["音调", config.pitchRate, -12, 12]] as const) {
        if (!Number.isInteger(value) || value < min || value > max) throw new Error(label + "超出 Seed 支持范围");
    }
    if (config.referenceMode === "voice" && !config.speaker.trim()) throw new Error("请选择官方音色或填写已有复刻音色 ID");
}

export type SeedAudioReference = { speaker: string } | { audio_url: string } | { audio_data: string } | { image_url: string } | { image_data: string };
export type SeedAudioMediaReference = { kind: "audio" | "image"; source: string; type: string; bytes?: number; durationMs?: number };

export function buildSeedAudioNativeRequest(model: string, prompt: string, instructions: string, value?: Partial<SeedAudioConfig>, media: SeedAudioMediaReference[] = []) {
    if (!isSeedAudioModel(model)) throw new Error("不支持的 Seed 音频模型");
    const config = resolveSeedAudioConfig(value);
    validateSeedAudioConfig(config);
    const textPrompt = buildSeedAudioPrompt(prompt, instructions);
    if (!prompt.trim()) throw new Error("请填写音频创作描述");
    if (Array.from(textPrompt).length > 3000) throw new Error("音频描述与声音指令合计不能超过 3000 个字符");
    if (textPrompt.includes("@音频[已移除]")) throw new Error("提示词仍引用已移除的音频，请修改后生成");
    const references: SeedAudioReference[] = [];
    if (config.referenceMode === "voice") references.push({ speaker: config.speaker.trim() });
    if (config.referenceMode === "audio" || config.referenceMode === "image") {
        const kind = config.referenceMode;
        if (!media.length || media.length > (kind === "audio" ? 3 : 1) || media.some((item) => item.kind !== kind)) throw new Error(kind === "audio" ? "请选择 1–3 条参考音频，不与图片或音色混用" : "请选择 1 张参考图片，不与音频或音色混用");
        for (const item of media) {
            if (!item.source) throw new Error("参考资源尚未完成或已失效，请重新选择");
            if (item.bytes !== undefined && item.bytes > 10 * 1024 * 1024) throw new Error("每个 Seed 参考资源不能超过 10 MB");
            if (kind === "audio" && item.durationMs !== undefined && item.durationMs > 30000) throw new Error("每条 Seed 参考音频不能超过 30 秒");
            if (kind === "audio" && !/^audio\/(mpeg|mp3|wav|x-wav|wave|ogg|opus)(;|$)/i.test(item.type)) throw new Error("参考音频需为 WAV、MP3 或 OGG Opus；裸 PCM 请先转换为可解码音频");
            if (kind === "image" && !/^image\/(jpeg|png|webp)(;|$)/i.test(item.type)) throw new Error("参考图片仅支持 JPEG、PNG 或 WebP");
            const data = item.source.match(/^data:[^;,]+;base64,([\s\S]+)$/)?.[1];
            if (item.source.startsWith("data:") && !data) throw new Error("参考资源编码无效");
            if (kind === "audio") references.push(data ? { audio_data: data } : { audio_url: item.source });
            else references.push(data ? { image_data: data } : { image_url: item.source });
        }
    }
    const audioCount = config.referenceMode === "audio" ? references.length : 0;
    for (const match of textPrompt.matchAll(/@音频(\d+)/g)) if (+match[1] < 1 || +match[1] > audioCount) throw new Error("提示词中的音频编号与当前所选参考不一致，请检查 @音频N");
    return { model: "seed-audio-1.0", text_prompt: textPrompt, ...(references.length ? { references } : {}), audio_config: { format: config.format, ...(config.sampleRate ? { sample_rate: config.sampleRate } : {}), speech_rate: config.speechRate, loudness_rate: config.loudnessRate, pitch_rate: config.pitchRate, enable_subtitle: config.enableSubtitle }, watermark: { aigc_watermark: config.aigcWatermark, aigc_metadata: { enable: config.metadataWatermark } } };
}

export function remapSeedAudioReferenceMarkers(text: string, previous: string[], next: string[]) {
    return text.replace(/@音频(\d+)/g, (marker, raw: string) => {
        const id = previous[Number(raw) - 1];
        const index = id ? next.indexOf(id) : -1;
        // Leave removed references visible; request validation must reject them rather than
        // silently retargeting a line to another speaker.
        return index < 0 ? (id ? "@音频[已移除]" : marker) : "@音频" + (index + 1);
    });
}
