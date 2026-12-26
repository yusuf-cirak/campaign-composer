# 15: Hazır dashboard ve izler

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §11; D33, D34

## Ne yapılacak

Uygulama açılınca Grafana'da dolu bir dashboard bulunur. Bir kampanyanın başlatmadan provider'a kadar izi tek yerde görülür.

## Önce bitmesi gerekenler

- [07: Gerçek LLM ile çalışma ve maliyet koruması](07-canli-mod.md)
- [13: Belirsiz sonuç, çökme ve kapanma](13-belirsiz-sonuc-ve-cokme.md)
- [20: Gönderimi durdurma ve bitirme](20-durdurma.md)
- [21: Kapalı adresler](21-kapali-adresler.md)

## Dikkat

- Temel log, metrik ve izler her ticket'ta kendi koduyla yazılır; burada eksikler tamamlanır ve dashboard kurulur.

## Kabul kriterleri

- [ ] Dashboard elle işlem yapmadan yüklenir
- [ ] Başlatma, River işi, hazırlama, batch, provider çağrısı ve webhook sonucu tek izde görünür
- [ ] `/metrics` spec §11'deki bütün metrikleri verir
- [ ] Metrik etiketlerinde kampanya veya müşteri ID'si bulunmaz
- [ ] Loglarda ve izlerde istek metni, telefon ve email bulunmadığı testle kanıtlanır
- [ ] `otel-lgtm` kapalıyken uygulama normal çalışır
