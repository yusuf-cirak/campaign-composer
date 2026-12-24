# 16: Eval seti

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §12; D28, D29

## Ne yapılacak

`make eval` gerçek LLM'in kural ve metin doğruluğunu ölçer, sonucu anlaşılır bir raporla gösterir.

## Önce bitmesi gerekenler

- [07: Gerçek LLM ile çalışma ve maliyet koruması](07-canli-mod.md)

## Dikkat

- Çalıştırmadan önce tahmini maliyet yazılır ve kullanıcıdan onay alınır.
- Kural örneklerinde JSON değil, seçilen müşteriler karşılaştırılır.

## Kabul kriterleri

- [ ] Yaklaşık 40 Türkçe örnek vardır: kural, içerik, desteklenmeyen koşul ve prompt injection
- [ ] Örnekler yazım hatası, belirsiz ifade, VEYA ve olumsuz koşul içerir
- [ ] Injection örnekleri kampanya dışı istek, sistem prompt'unu isteme ve kural dışına çıkarma denemelerini kapsar
- [ ] Rapor kategori başına başarı, hatalı örnek, token ve maliyeti gösterir
- [ ] Opus, Sonnet ve Haiku aynı setle çalıştırılabilir
- [ ] Güvenlik %100, kural doğruluğu en az %90 olmadan komut başarısız çıkar
- [ ] Değerlendirme kodu mock LLM ile `make test` içinde de sınanır
