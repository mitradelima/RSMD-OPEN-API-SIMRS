CREATE TABLE `ipsrspengeluaran` (
  `no_keluar` varchar(15) NOT NULL,
  `tanggal` date NOT NULL,
  `nip` varchar(20) NOT NULL,
  `keterangan` varchar(150) NOT NULL,
  PRIMARY KEY (`no_keluar`) USING BTREE,
  KEY `nip` (`nip`) USING BTREE,
  KEY `tanggal` (`tanggal`) USING BTREE,
  KEY `keterangan` (`keterangan`) USING BTREE,
  CONSTRAINT `ipsrspengeluaran_ibfk_1` FOREIGN KEY (`nip`) REFERENCES `petugas` (`nip`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=latin1 COLLATE=latin1_swedish_ci ROW_FORMAT=DYNAMIC;
