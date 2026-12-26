# Farklı kişi sayısı yalnızca hedef olarak gösterilir

Kitle sayılırken ve hazırlama bitince farklı kişi sayısı hesaplanır. Sonuçlar kanal başına izlenir.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D3.

## Elenen seçenekler

- **Hiç göstermemek:** Pazarlamacı 3.000 SMS ile 5.000 email'i toplayıp 8.000 kişiye ulaşacağını sanabilirdi.
- **"Kaç farklı kişiye teslim edildi" sayısı:** Sayaçlar kanal başınadır, bu sayı için `deliveries` taranırdı. Bu satırlar bitişten 7 gün sonra silindiği için geç gelen sonuç sayıyı güncelleyemezdi.
