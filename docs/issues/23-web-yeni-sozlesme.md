# 23: Ekran yeni API sözleşmesine geçer

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §7, §8; D40, D44, D46, D51, D52, D60

## Ne yapılacak

Prototip onaylandıktan sonra değişen kararlar ekrana ve sahte API'ye işlenir. Backend yazılmaya başlayınca iki taraf aynı sözleşmeyi konuşur.

## Önce bitmesi gerekenler

- [22: Arayüz testleri tarayıcısız çalışır](22-web-testleri-jsdom.md)

## Dikkat

- Yalnızca `web/` değişir, sahte API ile sınanır.
- Şemanın tek kaynağı spec §8'dir.

## Kabul kriterleri

- [ ] `schema.ts` spec §8 ile aynıdır: `delivery.status` `sending`, `cancelling`, `cancelled`, `completed`; `cancel_reason` ve `restarted` vardır; `pause` ve listedeki `decide_by` yoktur
- [ ] Durdur, Devam et ve Bitir yerine tek **İptal et** vardır; karar kutusu, geri sayım, "Karar bekliyor" yazısı ve bu kampanyaları listenin başına alma kalkar (D44)
- [ ] **İptal et** kaç kişiye gönderilmeyeceğini ve geri alınamayacağını yazar, odak **Vazgeç** düğmesinde başlar
- [ ] İptal edilen kanal nedenini gösterir: pazarlamacı, metin herkeste reddedildi veya provider isteği reddetti
- [ ] **Tekrar dene** `{"run": generation.run}` yollar
- [ ] "Yazım yarıda kaldı" yazısı `restarted` alanına bağlıdır; **Tekrar dene** sonrasında yanlışlıkla görünmez
- [ ] `generation.run` 0 iken ekran yanıtı kabul eder
- [ ] Kampanya oluştururken gelen `generation_in_progress` hata olarak görünür; aynı key'in 200 yanıtı kampanyayı açar
- [ ] İstek 2.000, talimat 500 karakterle sınırlıdır ve kutu bunu gösterir
- [ ] `refused`, `interrupted`, `not_editable`, `not_launchable`, `unrecognized_error` ve `unresolved_variable` için Türkçe metin vardır
- [ ] Hedefi 0 olan kanal takipte tamamlanmış ve boş görünür
