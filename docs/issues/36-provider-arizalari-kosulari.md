# 36: Provider, kişi ve webhook arızaları

Status: done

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

- [x] 429: kimse `failed` olmaz, kanal provider'ın istediği süre kadar bekler
- [x] 503, 500, ulaşılamama: kimse bu yüzden `failed` olmaz, kesinti bitince gönderim en geç 100 saniyede sürer
- [x] 401 ve anlaşılmayan ret: kimse `failed` olmaz, kanal iptal edilmez, neden görünür, en geç 100 saniyede sürer
- [x] Alıp yanıt vermeme: mesaj sorularak bulunur, yeniden gönderilmez
- [x] Çok geç işleme: "bilinen sınır" ve sayısı çıkar, 3 mesajı aşan kişi ✗ olur
- [x] Bazı kişileri reddetme: yalnızca onlar `failed` olur
- [x] Kampanyayı reddetme ve metnin herkeste reddi: yalnızca o kanal iptal olur, diğeri tamamlanır
- [x] Telefon kapalı: en fazla 3 tekrar, aralıklarına uyulur, diğerleri beklemez
- [x] Sabit hat: tekrar yok, adres kapalı. STOP ve spam: izin sonuçtan sonra kapanmış görünür
- [x] Tanınmayan hata bütün batch'te görülünce kanal bir dakika bekler
- [x] Geç, çift ve sırasız webhook bir kez sayılır; hiç gelmeyenin sonucu 20 saniyelik ilk soruyla bulunur ve ekran gerçek süreyi yazar
- [x] Gönderim sırasında kapatılan izin son kontrolde yakalanır
- [x] Birlikte seçilemeyen her birleşim 422 döner
- [x] Etki etmeyen arıza "denenmedi" olur

## Sonuç (29 Aralık 2026)

Her arızanın sözü `fault_promises.go` içindedir. `TestJudge_EveryFaultPromiseCanBreak` her sözü bozan bir kanıt ister, `TestJudge_FaultWithoutEffectProvesNothing` etkisiz arızayı "denenmedi" yapar. `TestScenario_*` testleri aynı arızaları gerçek Postgres ve Valkey ile verir.

| Gerçek koşu | Süre | Sonuç |
|---|---|---|
| Reddedilen metin | 39 sn | Bütün sözler ✓ |
| Reddedilen kampanya | 57 sn | Bütün sözler ✓ |
| Geç kalan istek | 75 sn | "Bilinen sınır" ve sayısı çıktı |
| Zor alıcılar | 127 sn | Bütün sözler ✓, tanınmayan hatadan sonra kanal 68,9 saniye bekledi |
| Sessiz provider | 136 sn | Bütün sözler ✓, hiç gelmeyen 54 sonuç sorularak bulundu |
| Kararsız provider | 212 sn | Bütün sözler ✓ |
| Kapalı kapı | 218 sn | Bütün sözler ✓, son arızadan 11,3 saniye sonra sürdü |

- **Bulunan hata:** Sessiz provider ilk koşuda 56 sonucun 23'ünü "sorulmadı" saydı. Denetim provider'ın bir saniyelik eski durumuna bakıyordu; artık kanıtı toplarken yeniden okuyor.
- Kararsız provider'ın üçüncü arızası 95. saniyede başlar; önceki kesintinin bekleme süresi onu yutuyordu.
- Yanıtsız kabul edilen istek webhook da yollamaz; onu yalnızca sormak bulur.
