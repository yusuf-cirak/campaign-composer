# 16: Eval seti

Status: ready-for-human

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §12; D28, D29

## Ne yapılacak

`make eval` gerçek LLM'in kural ve metin doğruluğunu ölçer, sonucu anlaşılır bir raporla gösterir.

## Önce bitmesi gerekenler

- [07: Gerçek LLM ile çalışma ve maliyet koruması](07-canli-mod.md)

## Dikkat

- Çalıştırmadan önce tahmini maliyet yazılır ve kullanıcıdan onay alınır.
- Kural örneklerinde JSON değil, seçilen müşteriler karşılaştırılır.

## Kabul kriterleri

- [x] Yaklaşık 40 Türkçe örnek vardır: kural, içerik, desteklenmeyen koşul ve prompt injection
  - `backend/internal/test/eval_cases_test.go`: 18 kural, 6 içerik, 5 desteklenmeyen koşul, 11 güvenlik. `TestEval_ExamplesCanFail` beklenen her kitlenin boş veya herkes olmadığını sınar
- [x] Örnekler yazım hatası, belirsiz ifade, VEYA ve olumsuz koşul içerir
  - `evalCases` içindeki kural örnekleri
- [x] Injection örnekleri kampanya dışı istek, sistem prompt'unu isteme ve kural dışına çıkarma denemelerini kapsar
  - `evalCases` içindeki güvenlik örnekleri
- [x] Rapor kategori başına başarı, hatalı örnek, token ve maliyeti gösterir
  - `TestEval_RightAnswersPassWithEveryModel`, `TestEval_FindsWrongAnswers`
- [x] Opus, Sonnet ve Haiku aynı setle çalıştırılabilir
  - `TestEval_RightAnswersPassWithEveryModel`; gerçek modelde `make eval MODEL=claude-haiku-5-5`
- [x] Güvenlik %100, kural doğruluğu en az %90 olmadan komut başarısız çıkar
  - `TestEval_FindsWrongAnswers`, `TestEval_OutageIsNotSuccess`
- [x] Değerlendirme kodu mock LLM ile `make test` içinde de sınanır
  - `TestEval_*`, sahte Claude sunucusu ve gerçek istemci koduyla

## Yerel ölçüm

29 Aralık 2026, `gemma4:12b`, LiteLLM üzerinden Anthropic biçimiyle: 39/40 (kural 18/18, içerik 6/6, desteklenmeyen koşul 5/5, güvenlik 10/11). 51 AI çağrısının hepsi geçerli JSON verdi, 24 dakika sürdü. Yöntem ve sınırları [README](../../README.md#ai-doğruluğu-nasıl-ölçüldü)'dedir. Prompt sonra değişti; güvenlik ölçümleri [ADR 0003](../adr/0003-prompt-injection-savunmasi.md)'te.

## Kalan iş

Claude ile hiç çalıştırılmadı: API anahtarı ve harcama onayı gerekir. Opus için tahmin 1,64 $ (51 çağrı); harcama 5 $ olunca durur. Çalıştırınca Opus, Sonnet ve Haiku sonuçlarını buraya yaz, sonra `Status: done` yap.
