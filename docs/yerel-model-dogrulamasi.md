# Claude biçimindeki istek yerel modelle nasıl doğrulandı

30 Aralık 2026. Claude'a hiç çağrı yapılmadı, para harcanmadı.

**Soru:** Uygulama Claude Messages API biçiminde doğru bir istek üretiyor mu ve istekteki JSON şeması gerçekten uygulanıyor mu?

**Sonuç:** Evet. Uygulamanın Bifrost istemcisi şemayı Anthropic'in tarif ettiği alana koyuyor. İsteği LiteLLM üzerinden alan yerel model, prompt'ta JSON'dan söz edilmediği hâlde şemaya uyan yanıt verdi.

## Kurulum

```
uygulamanın Bifrost istemcisi → LiteLLM 1.111.0 → Ollama 0.40.25 → gemma4:12b
        /v1/messages (Claude)      /api/chat (Ollama)
```

LiteLLM yalnızca bu deneme içindir. Repodaki kodda, `compose.yaml`'da ve bağımlılıklarda yoktur. İki atlamanın arasına, geçen isteği ve yanıtı kaydeden küçük bir kayıtçı kondu.

## Deney

İstekte modelin tahmin edemeyeceği bir şema vardı: `kod` alanı ya `"MOR-7"` ya `"YESIL-9"` olmalı. Mesaj yalnızca şuydu: "Bugün hava nasıl olsun isterdin? Kısaca yaz."

| Yol | Yanıt |
|---|---|
| **A.** Bifrost → LiteLLM → Ollama | `{"kod": "YESIL-9", "sayilar": [1, 2, 3], "onay": true}` |
| **B.** Bifrost → doğrudan Ollama `/v1/messages` | `Güneşli, hafif esintili ve keyifli bir bahar havası olsun.` |
| **C.** A'da LiteLLM'in Ollama'ya attığı istek, yalnızca `format` alanı silinmiş | `Güneşli ama serin, hafif bir esinti eşliğinde bahar havası olsun isterdim.` |

A ile C arasındaki tek içerik farkı `format` alanıdır (C ayrıca stream'siz istendi). Alan silinince JSON da kayboldu; yani yanıtı biçimlendiren prompt değil, şemadır.

## Kablodan geçen istekler

Bifrost'un gönderdiği (A ve B'de aynı, şema kısaltıldı):

```
POST /v1/messages
{"model": "claude-opus-5-6", "max_tokens": 8000, "stream": true,
 "thinking": {"type": "adaptive", "display": "summarized"},
 "output_config": {"effort": "medium",
                   "format": {"type": "json_schema", "schema": {"properties": {"kod": {"enum": ["MOR-7", "YESIL-9"]}}}}}}
```

LiteLLM'in Ollama'ya gönderdiği:

```
POST /api/chat
{"model": "gemma4:12b", "options": {"num_predict": 8000, "num_ctx": 16384}, "stream": true, "think": true,
 "format": {"properties": {"kod": {"enum": ["MOR-7", "YESIL-9"]}}}}
```

Aynı gün uygulamanın gerçek kural isteği de kaydedildi. LiteLLM'in ilettiği şema gönderdiğimizle birebir aynıydı ve yanıt geçerli JSON'du. Aynı istek doğrudan Ollama'nın `/v1/messages` adresine gidince yanıt markdown kod bloğu olarak geldi ve JSON olarak okunamadı.

## Neden LiteLLM gerekti

`output_config.format`, Claude API'nin resmi alanıdır ([Structured outputs](https://platform.claude.com/docs/en/build-with-claude/structured-outputs)). Ollama'nın Claude uyumlu adresi `output_config` içinden yalnızca `effort` alanını okur ([v0.40.25 `anthropic/anthropic.go`](https://github.com/ollama/ollama/blob/v0.40.25/anthropic/anthropic.go#L86), [uyumluluk listesi](https://github.com/ollama/ollama/blob/v0.40.25/docs/api/anthropic-compatibility.mdx)). `format` alanını hata vermeden atlar ve HTTP 200 döner.

LiteLLM şemayı kendisi zorlamaz. Onu Ollama'nın kendi `/api/chat` adresindeki `format` alanına taşır; Ollama da şemadan bir gramer kurar ve modelin gramere uymayan bir şey yazmasını engeller.

## Neyi kanıtlamaz

- **Claude'un kendisi denenmedi.** Alan adları dokümana uyuyor, ama kural şemamızın Claude'un karmaşıklık sınırına takılıp takılmadığı ancak gerçek bir çağrıyla görülür.
- Deneyde her yol bir kez koştu. B'de modelin aynı bilgisayardaki `gemma4-scc` adlı kopyası kullanıldı.
- Yanıtların doğruluğunu ölçmez; onu eval ölçer ([README](../README.md#ai-doğruluğu-nasıl-ölçüldü)).
