# 41: Hepsini çalıştır ve geçmiş

Status: done

**Kaynak:** D63; spec §14 (Koşular); [ADR 0036](../adr/0036-senaryo-modu.md)

## Ne yapılacak

Tek düğme 18 koşuyu sırayla çalıştırır ve tek sonuçta toplar.

## Önce bitmesi gerekenler

- [40](40-senaryo-ekrani.md)

## Dikkat

- Kendiliğinden tekrar yoktur; tekrar gerçek bir hatayı gizleyebilir.
- 18 koşunun her biri en az bir kez gerçekten çalıştırılır; ✗ çıkarsa bulunan hata ayrı ticket olur. Düzeltmesi bir kararı değiştiriyorsa önce kullanıcıya sorulur.

## Kabul kriterleri

- [x] Hiçbir koşuda yer almayan arıza `make test`'i düşürür
- [x] ✗ veya "denenmedi" çıkınca sıradakine geçilir; kısa koşular önce gelir
- [x] Durdurmak süren koşuyu durdurur, kalanları iptal eder
- [x] Ölen `runner` kaldığı koşudan sürdürür
- [x] Başka kampanya sürüyorsa bekler ve nedenini yazar
- [x] Başlamadan önce sayı ve tahmini süre, sürerken "5 / 18" ve kalan süre görünür
- [x] Geçmişte tek satırdır: en kötü sonuç ve sayılar; açılınca koşular listelenir
- [x] Docker yoksa süreç öldüren koşular "denenmedi" olur ve nedeni yazar
- [x] 18 koşunun sonucu ve toplam süresi buraya yazılır; tahmin (50-55 dakika) spec ve D63'te ölçümle değiştirilir

## Sonuç

29 Aralık 2026, `docker compose` ortamında ve test modunda, tek seri. **18 koşunun 18'i "Tutuldu", toplam 37 dakika 8 saniye.** Bozulan söz ve denenmeyen arıza yok.

| Koşu | Süre |
|---|---|
| `ai_error` | 4 sn |
| `ai_broken` | 3 sn |
| `refused_text` | 44 sn |
| `refused_campaign` | 68 sn |
| `valkey_death` | 74 sn |
| `late_request` | 88 sn |
| `interrupted_cancel` | 91 sn |
| `ai_silence` | 113 sn |
| `hard_recipients` | 128 sn |
| `lost_receipt` | 125 sn |
| `death_in_outage` | 155 sn |
| `silent_provider` | 139 sn |
| `all_down` | 139 sn |
| `ai_worker_death` | 138 sn |
| `bad_day` | 152 sn |
| `unsteady_provider` | 205 sn |
| `closed_door` | 233 sn |
| `missed_results` | 329 sn |

**Sonradan bulunan hata:** Aynı gün `make test` içindeki bir koşu, izinler doğru kapandığı halde "Bozuldu" verdi. `runner` saniyede bir yaptığı eski okumaya güveniyordu: son şikâyet işlenmeden koşuyu bitirebiliyor, izinleri yeniden okumadan hüküm verebiliyordu. Uygulamada hata yoktu. Aynı nedenle provider'ın son olayı zaman çizgisine yazılmayabiliyordu. Üçü de düzeltildi; `TestScenario_OldReadingsDoNotJudge` düzeltmeler olmadan düşer. Tablodaki seri bu düzeltmeden önce koştu.
