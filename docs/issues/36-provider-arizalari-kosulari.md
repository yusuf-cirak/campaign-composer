# 36: Provider, kişi ve webhook arızaları

Status: ready-for-agent

**Kaynak:** D63, D65; spec §14; [ADR 0036](../adr/0036-senaryo-modu.md)

## Ne yapılacak

Koşuya provider, kişi, webhook ve izin arızaları eklenir; her biri kendi sözüyle denetlenir.

## Önce bitmesi gerekenler

- [33](33-provider-ariza-plani.md)
- [35](35-sozlerin-denetimi.md)

## Dikkat

- Kişi arızası adresi kapatır ve izni siler, geri açılmaz; bu yüzden koşu başına 10 kişiyle sınırlıdır.
- `next_check_at` yalnızca koşunun kampanyasında öne çekilir; sistemin yazdığı saat önce kanıt olarak saklanır.
- %25'e kadar sapma eklenir, beklenen süre aralık olarak denetlenir.

## Kabul kriterleri

- [ ] 429: kimse `failed` olmaz, kanal provider'ın istediği süre kadar bekler
- [ ] 503, 500, ulaşılamama: kimse bu yüzden `failed` olmaz, kesinti bitince gönderim en geç 100 saniyede sürer
- [ ] 401 ve anlaşılmayan ret: kimse `failed` olmaz, kanal iptal edilmez, neden görünür, en geç 100 saniyede sürer
- [ ] Alıp yanıt vermeme: mesaj sorularak bulunur, yeniden gönderilmez
- [ ] Çok geç işleme: "bilinen sınır" ve sayısı çıkar, 3 mesajı aşan kişi ✗ olur
- [ ] Bazı kişileri reddetme: yalnızca onlar `failed` olur
- [ ] Kampanyayı reddetme ve metnin herkeste reddi: yalnızca o kanal iptal olur, diğeri tamamlanır
- [ ] Telefon kapalı: en fazla 3 tekrar, aralıklarına uyulur, diğerleri beklemez
- [ ] Sabit hat: tekrar yok, adres kapalı. STOP ve spam: izin sonuçtan sonra kapanmış görünür
- [ ] Tanınmayan hata bütün batch'te görülünce kanal bir dakika bekler
- [ ] Geç, çift ve sırasız webhook bir kez sayılır; hiç gelmeyenin sonucu 20 saniyelik ilk soruyla bulunur ve ekran gerçek süreyi yazar
- [ ] Gönderim sırasında kapatılan izin son kontrolde yakalanır
- [ ] Birlikte seçilemeyen her birleşim 422 döner
- [ ] Etki etmeyen arıza "denenmedi" olur
